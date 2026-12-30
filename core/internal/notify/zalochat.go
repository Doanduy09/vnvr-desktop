package notify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/zca"
)

// Sending as a personal Zalo account (package zca). Zalo has no such interface
// for others and may lock an account that is used this way: VNVR only sends,
// one message at a time, and never listens.

// Sign-in states.
const (
	SignInStarting = "starting" // asking Zalo for a QR code
	SignInQR       = "qr"       // QR code shown, waiting for the phone
	SignInScanned  = "scanned"  // scanned, to be confirmed on the phone
	SignInDone     = "done"
	SignInExpired  = "expired"
	SignInDeclined = "declined"
	SignInOther    = "other" // another account than the identity's
	SignInFailed   = "failed"
	SignInStopped  = "stopped"
)

const (
	// signInTTL ends a sign-in nobody finishes.
	signInTTL = 5 * time.Minute
	// sendLimit is the longest one message may take.
	sendLimit = 3 * time.Minute
	// freshFor: a refusal this soon after opening is not about the sign-in.
	freshFor = 5 * time.Minute
)

// SignInState is what the UI shows while an account signs in.
type SignInState struct {
	State    string
	QR       []byte // PNG
	Name     string // who scanned
	Identity string // set when done
	Err      error
}

type signIn struct {
	state  SignInState
	cancel context.CancelFunc
}

// account is an identity's open Zalo account.
type account struct {
	mu     sync.Mutex // one message at a time
	a      *zca.Account
	opened time.Time
	sent   time.Time
	saved  []byte
}

func (c *account) close() {
	if c.a != nil {
		c.a.Close()
		c.a = nil
	}
}

func zaloErr(err error) error {
	var e *zca.Error
	switch {
	case errors.Is(err, zca.ErrNetwork):
		return ErrNetwork
	case errors.Is(err, zca.ErrSignedOut):
		return ErrSignedOut
	case errors.As(err, &e):
		return &APIError{Status: 400, Description: fmt.Sprintf("%s (%d)", e.Message, e.Code)}
	}
	return err
}

// StartSignIn asks Zalo for a QR code. id signs an identity in again; empty
// adds one, with alerts on or not. A sign-in still going on is stopped.
func (n *Notifier) StartSignIn(ctx context.Context, id string, alerts bool) (SignInState, error) {
	n.load(ctx)
	if id != "" {
		if i, ok := n.Identity(ctx, id); !ok || i.Provider != ZaloChat {
			return SignInState{}, ErrNoIdentity
		}
	}
	n.CancelSignIn()
	sctx, cancel := context.WithTimeout(n.ctx, signInTTL)
	s := &signIn{state: SignInState{State: SignInStarting}, cancel: cancel}
	n.mu.Lock()
	n.signing = s
	n.mu.Unlock()
	go n.signIn(sctx, s, id, alerts)
	return s.state, nil
}

func (n *Notifier) setSignIn(s *signIn, st SignInState) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if s.state.State == SignInStopped {
		return false
	}
	s.state = st
	return true
}

func (n *Notifier) signIn(ctx context.Context, s *signIn, id string, alerts bool) {
	defer s.cancel()
	a, who, err := zca.SignIn(ctx, n.o.ZaloChat, func(st zca.Step) {
		if st.QR != nil {
			n.setSignIn(s, SignInState{State: SignInQR, QR: st.QR})
		} else {
			n.setSignIn(s, SignInState{State: SignInScanned, Name: st.Name})
		}
	})
	switch {
	case errors.Is(err, zca.ErrExpired), errors.Is(err, context.DeadlineExceeded):
		n.setSignIn(s, SignInState{State: SignInExpired})
		return
	case errors.Is(err, zca.ErrDeclined):
		n.setSignIn(s, SignInState{State: SignInDeclined})
		return
	case err != nil:
		if ctx.Err() == nil {
			n.log.Warn("notify: Zalo sign-in failed", "err", err)
		}
		n.setSignIn(s, SignInState{State: SignInFailed, Err: zaloErr(err)})
		return
	}
	n.mu.Lock()
	if s.state.State == SignInStopped {
		n.mu.Unlock()
		n.leave(a)
		return
	}
	// The same account again is the same identity.
	i := Identity{ID: id, Provider: ZaloChat, Enabled: alerts}
	for _, x := range n.ids {
		if id == "" && x.Provider == ZaloChat && x.AccountID == who.ID || id != "" && x.ID == id {
			i = x.clone()
		}
	}
	n.mu.Unlock()
	if i.AccountID != "" && i.AccountID != who.ID {
		// Its chats are the other account's.
		n.leave(a)
		n.setSignIn(s, SignInState{State: SignInOther, Name: who.Name})
		return
	}
	if i.ID == "" {
		i.ID = newIdentityID()
	}
	i.Account, i.AccountID, i.Lost = cut(who.Name, maxName), who.ID, false
	secret := string(a.Session())
	i, err = n.put(context.WithoutCancel(ctx), i, &secret)
	if err != nil {
		n.leave(a)
		n.setSignIn(s, SignInState{State: SignInFailed, Err: err})
		return
	}
	c := n.account(i.ID)
	c.mu.Lock()
	c.close()
	c.a, c.opened, c.saved = a, n.o.Now(), []byte(secret)
	c.mu.Unlock()
	n.log.Info("notify: Zalo account signed in", "id", i.ID)
	n.setSignIn(s, SignInState{State: SignInDone, Name: who.Name, Identity: i.ID})
}

// leave signs out an account that is not kept.
func (n *Notifier) leave(a *zca.Account) {
	ctx, cancel := context.WithTimeout(n.ctx, 20*time.Second)
	defer cancel()
	if err := a.SignOut(ctx); err != nil {
		n.log.Warn("notify: not signed out at Zalo", "err", err)
	}
}

// SignIn returns the latest sign-in (State "" when none).
func (n *Notifier) SignIn() SignInState {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.signing == nil {
		return SignInState{}
	}
	return n.signing.state
}

// CancelSignIn stops a sign-in that is still going on.
func (n *Notifier) CancelSignIn() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if s := n.signing; s != nil && (s.state.State == SignInStarting || s.state.State == SignInQR || s.state.State == SignInScanned) {
		s.state = SignInState{State: SignInStopped}
		s.cancel()
	}
}

func (n *Notifier) account(id string) *account {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := n.accounts[id]
	if c == nil {
		c = &account{}
		n.accounts[id] = c
	}
	return c
}

// open makes c ready to use; c.mu is held.
func (n *Notifier) open(ctx context.Context, id string, c *account) error {
	if c.a != nil {
		return nil
	}
	n.mu.Lock()
	i := n.find(id)
	n.mu.Unlock()
	if i == nil {
		return ErrNoIdentity
	}
	a, _, err := zca.Open(ctx, n.o.ZaloChat, []byte(i.secret))
	if err != nil {
		return zaloErr(err)
	}
	c.a, c.opened, c.saved = a, n.o.Now(), []byte(i.secret)
	n.keepSession(id, c)
	return nil
}

// keepSession saves the sign-in when Zalo renewed it; c.mu is held.
func (n *Notifier) keepSession(id string, c *account) {
	s := c.a.Session()
	if len(s) == 0 || bytes.Equal(s, c.saved) {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	i := n.find(id)
	if i == nil {
		return // removed meanwhile
	}
	if err := n.o.Vault.Put(secretKey(id), s); err != nil {
		n.log.Warn("notify: renewed Zalo sign-in not saved", "err", err)
		return
	}
	next := *i
	next.secret = string(s)
	n.ids = slices.Clone(n.ids)
	n.ids[slices.Index(n.ids, i)] = &next
	c.saved = s
}

// withAccount runs f with the open account of id. A refusal some time after
// opening may mean the sign-in ended, so f then gets one more try with the
// account opened anew, which tells.
func (n *Notifier) withAccount(ctx context.Context, id string, f func(context.Context, *zca.Account) error) error {
	ctx, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	defer context.AfterFunc(n.ctx, cancel)()
	c := n.account(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := n.open(ctx, id, c); err != nil {
		return err
	}
	err := f(ctx, c.a)
	var refused *zca.Error
	if errors.As(err, &refused) && n.o.Now().Sub(c.opened) >= freshFor {
		c.close()
		if err := n.open(ctx, id, c); err != nil {
			return err
		}
		err = f(ctx, c.a)
	}
	if ctx.Err() != nil {
		c.close() // it may still be busy with the call given up
	} else {
		n.keepSession(id, c)
	}
	return zaloErr(err)
}

func (n *Notifier) zaloSend(ctx context.Context, id, chat, text string, img []byte) error {
	kind, to, ok := strings.Cut(chat, ":")
	if !ok {
		return ErrChatNotFound
	}
	return n.withAccount(ctx, id, func(ctx context.Context, a *zca.Account) error {
		c := n.account(id)
		if wait := n.o.ZaloGap - time.Since(c.sent); wait > 0 && !c.sent.IsZero() {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
		defer func() { c.sent = time.Now() }()
		return a.Send(ctx, to, kind == "group", text, img)
	})
}

// Threads lists the friends and groups a Zalo Chat identity can send to.
func (n *Notifier) Threads(ctx context.Context, id string) ([]Chat, error) {
	i, ok := n.Identity(ctx, id)
	if !ok || i.Provider != ZaloChat {
		return nil, ErrNoIdentity
	}
	if i.Lost {
		return nil, ErrSignedOut
	}
	out := []Chat{}
	err := n.withAccount(ctx, id, func(ctx context.Context, a *zca.Account) error {
		l, err := a.Threads(ctx)
		out = out[:0]
		for _, t := range l {
			kind := "user:"
			if t.Group {
				kind = "group:"
			}
			out = append(out, Chat{ID: kind + t.ID, Name: cut(t.Name, maxName)})
		}
		return err
	})
	if errors.Is(err, ErrSignedOut) {
		n.lost(context.WithoutCancel(ctx), id, true)
	}
	return out, err
}

func (n *Notifier) signOut(c *account, secret string, lost bool) {
	if c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
	} else {
		c = &account{}
	}
	if lost {
		c.close()
		return
	}
	if c.a == nil {
		ctx, cancel := context.WithTimeout(n.ctx, 30*time.Second)
		defer cancel()
		a, _, err := zca.Open(ctx, n.o.ZaloChat, []byte(secret))
		if err != nil {
			return
		}
		c.a = a
	}
	n.leave(c.a)
	c.a = nil
}

// checkAccounts opens every Zalo account once a day, so that a sign-in that
// ended is noticed before an alert depends on it.
func (n *Notifier) checkAccounts() {
	wait := time.Minute
	for {
		select {
		case <-n.ctx.Done():
			return
		case <-time.After(wait):
		}
		n.CheckAccounts(n.ctx)
		wait = 24 * time.Hour
	}
}

// CheckAccounts opens every Zalo account anew.
func (n *Notifier) CheckAccounts(ctx context.Context) {
	for _, i := range n.Identities(ctx) {
		if i.Provider != ZaloChat || i.Lost {
			continue
		}
		c := n.account(i.ID)
		c.mu.Lock()
		c.close()
		octx, cancel := context.WithTimeout(ctx, time.Minute)
		err := n.open(octx, i.ID, c)
		cancel()
		c.mu.Unlock()
		if errors.Is(err, ErrSignedOut) {
			n.lost(ctx, i.ID, true)
		}
	}
}
