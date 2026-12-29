package ask

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/rules"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
	"github.com/vnvr-app/vnvr-desktop/core/internal/vault"
)

const (
	servicesKey = "ai.cloud.services"
	checksKey   = "ai.cloud.checks"
	usageKey    = "ai.cloud.usage"
	vaultPrefix = "ai-cloud/"

	// MaxServices and MaxChecks (per camera) bound what one user sets up.
	MaxServices = 8
	MaxChecks   = 4

	// MinEvery is the shortest time between two pictures of a check.
	MinEvery = 10
	maxEvery = 86400

	parallel   = 4
	maxBackoff = time.Hour
)

// Check is a question asked about a camera from time to time.
type Check struct {
	ID       string `json:"id"`
	DeviceID string `json:"deviceId"`
	Channel  int    `json:"channel"`
	Service  string `json:"service"`
	// Name is the event it creates, as the user calls it.
	Name     string `json:"name"`
	Question string `json:"question"`
	Every    int    `json:"every"` // seconds
	// Zone is the area whose picture is sent; empty: the whole picture.
	Zone string `json:"zone,omitempty"`
	// Schedule is as in rules.Spec: "" is always.
	Schedule string `json:"schedule,omitempty"`
	Enabled  bool   `json:"enabled"`
}

var idRE = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

// Normalize checks and tidies c.
func (c *Check) Normalize() error {
	c.Name, c.Question = strings.TrimSpace(c.Name), strings.TrimSpace(c.Question)
	switch {
	case !idRE.MatchString(c.ID), c.Zone != "" && !idRE.MatchString(c.Zone), !rules.ValidSchedule(c.Schedule):
		return problem("Invalid parameters")
	case !plain(c.Name, 1, 40):
		return problem("Give the check a name of up to 40 characters.")
	case !plain(strings.ReplaceAll(c.Question, "\n", " "), 3, 500):
		return problem("Write a question of 3 to 500 characters.")
	case c.Every < MinEvery || c.Every > maxEvery:
		return problem("A check runs at most every 10 seconds and at least once a day.")
	}
	return nil
}

// State is how a check does.
type State struct {
	CheckID string    `json:"checkId"`
	LastAt  time.Time `json:"lastAt,omitzero"`
	Answer  Verdict   `json:"answer,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	Error   string    `json:"error,omitempty"`
	// Data fills Error's placeholders.
	Data map[string]string `json:"data,omitempty"`
}

// Options wire a Runner.
type Options struct {
	Store  store.Store
	Vault  vault.Vault
	Client *Client
	// Grab takes a picture of a camera. ErrGone: there is no such camera.
	Grab func(ctx context.Context, deviceID string, channel int) ([]byte, error)
	// Zone finds an area of a camera.
	Zone func(ctx context.Context, deviceID string, channel int, id string) (zone.Zone, bool)
	// Used reports whether something else than a check needs a service.
	Used func(id string) bool
	// Exists reports whether a camera is still there.
	Exists func(ctx context.Context, deviceID string, channel int) bool
	// Paused stops every check while AI is paused.
	Paused func(ctx context.Context) bool
	// On reports whether AI is on for the camera; its questions wait while it
	// is off. nil: always.
	On func(ctx context.Context, deviceID string, channel int) bool
	// Begin stores an event and gives its id; End ends it.
	Begin  func(ctx context.Context, c Check, jpg []byte, at time.Time) int64
	End    func(ctx context.Context, eventID int64, at time.Time)
	Logger *slog.Logger
	// Tick is how often checks are looked at (default 2 s).
	Tick time.Duration
	Now  func() time.Time
}

// ErrGone is Grab's answer for a camera that was removed.
var ErrGone = errors.New("camera removed")

// Runner asks the checks' questions when they are due.
type Runner struct {
	o   Options
	cfg sync.Mutex // changes of services and checks

	mu     sync.Mutex
	state  map[string]*run // by checkKey
	used   usage
	cancel context.CancelFunc
	wg     sync.WaitGroup
	sem    chan struct{}
}

type run struct {
	State
	spec  Check
	next  time.Time
	wait  time.Duration
	busy  bool
	event int64 // open while the answer stays yes
}

type usage struct {
	Day   string         `json:"day"`
	Count map[string]int `json:"count"`
}

// New returns a Runner; Start makes it work.
func New(o Options) *Runner {
	if o.Client == nil {
		o.Client = &Client{}
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	if o.Tick <= 0 {
		o.Tick = 2 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Runner{o: o, state: map[string]*run{}, sem: make(chan struct{}, parallel)}
}

func checkKey(c Check) string { return c.DeviceID + "\x00" + strconv.Itoa(c.Channel) + "\x00" + c.ID }

func (r *Runner) load(ctx context.Context, key string, out any) error {
	v, err := r.o.Store.GetSetting(ctx, key)
	if errors.Is(err, store.ErrNotFound) || err == nil && v == "" {
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal([]byte(v), out) != nil {
		return nil // a newer version wrote it
	}
	return nil
}

func (r *Runner) save(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return r.o.Store.SetSetting(ctx, key, string(b))
}

// Services lists the accounts.
func (r *Runner) Services(ctx context.Context) ([]Service, error) {
	out := []Service{}
	err := r.load(ctx, servicesKey, &out)
	return out, err
}

// Checks lists every camera's checks.
func (r *Runner) Checks(ctx context.Context) ([]Check, error) {
	out := []Check{}
	err := r.load(ctx, checksKey, &out)
	return out, err
}

// HasKey reports whether a service's key is on this computer.
func (r *Runner) HasKey(id string) bool {
	b, err := r.o.Vault.Get(vaultPrefix + id)
	return err == nil && len(b) > 0
}

// PutService adds a service (no ID) or changes one, after it answered about a
// drawn test picture. An empty key keeps the one there is, for the same
// service at the same address only.
func (r *Runner) PutService(ctx context.Context, s Service, key string) (Service, error) {
	if err := s.Normalize(); err != nil {
		return s, err
	}
	r.cfg.Lock()
	defer r.cfg.Unlock()
	list, err := r.Services(ctx)
	if err != nil {
		return s, err
	}
	at := slices.IndexFunc(list, func(x Service) bool { return x.ID == s.ID })
	switch {
	case s.ID != "" && at < 0:
		return s, problem("Not found.")
	case s.ID == "" && len(list) >= MaxServices:
		return s, problem("Remove an AI provider first: 8 is the most.")
	}
	key = strings.TrimSpace(key)
	if !plain(key, 0, 500) {
		return s, problem("The key is not valid.")
	}
	fresh := key != ""
	if !fresh && at >= 0 && list[at].Kind == s.Kind && list[at].URL == s.URL {
		b, _ := r.o.Vault.Get(vaultPrefix + s.ID)
		key = string(b)
	}
	if key == "" && s.Kind != KindCustom {
		return s, problem("Enter the provider's API key.")
	}
	q := "Is there a yellow circle in this picture?"
	if s.Kind == KindVision {
		q = "Ball"
	}
	if _, err := r.o.Client.Ask(ctx, s, key, TestPicture(), q); err != nil {
		return s, err
	}
	if s.ID == "" {
		for i := 1; ; i++ {
			s.ID = "s" + strconv.Itoa(i)
			if !slices.ContainsFunc(list, func(x Service) bool { return x.ID == s.ID }) {
				break
			}
		}
		list = append(list, s)
	} else {
		list[at] = s
	}
	// Also "no key": one left by a service with this id is not this one's.
	if err := r.o.Vault.Put(vaultPrefix+s.ID, []byte(key)); err != nil {
		return s, err
	}
	if err := r.save(ctx, servicesKey, list); err != nil {
		return s, err
	}
	r.hurry()
	return s, nil
}

// RemoveService forgets a service no check uses, and its key.
func (r *Runner) RemoveService(ctx context.Context, id string) error {
	r.cfg.Lock()
	defer r.cfg.Unlock()
	list, err := r.Services(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(list, func(x Service) bool { return x.ID == id })
	if at < 0 {
		return problem("Not found.")
	}
	checks, err := r.Checks(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(checks, func(c Check) bool { return c.Service == id && r.o.Exists(ctx, c.DeviceID, c.Channel) }) {
		return problem("A camera still uses this AI provider. Remove its questions first.")
	}
	if r.o.Used != nil && r.o.Used(id) {
		return problem("A scenario still uses this AI provider. Change the scenario first.")
	}
	// What is left of it belongs to cameras that were removed.
	if err := r.save(ctx, checksKey, slices.DeleteFunc(checks, func(c Check) bool { return c.Service == id })); err != nil {
		return err
	}
	if err := r.o.Vault.Delete(vaultPrefix + id); err != nil && !errors.Is(err, vault.ErrNotFound) {
		return err
	}
	return r.save(ctx, servicesKey, slices.Delete(list, at, at+1))
}

// PutChecks replaces a camera's checks.
func (r *Runner) PutChecks(ctx context.Context, deviceID string, channel int, checks []Check) error {
	r.cfg.Lock()
	defer r.cfg.Unlock()
	if len(checks) > MaxChecks {
		return problem("A camera can have up to 4 checks.")
	}
	services, err := r.Services(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := range checks {
		c := &checks[i]
		c.DeviceID, c.Channel = deviceID, channel
		if err := c.Normalize(); err != nil {
			return err
		}
		if seen[c.ID] || !slices.ContainsFunc(services, func(s Service) bool { return s.ID == c.Service }) {
			return problem("Choose an AI provider.")
		}
		seen[c.ID] = true
	}
	all, err := r.Checks(ctx)
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(c Check) bool { return c.DeviceID == deviceID && c.Channel == channel })
	return r.save(ctx, checksKey, append(all, checks...))
}

// Try asks a check's question once, now, about the camera's picture.
func (r *Runner) Try(ctx context.Context, c Check) (Answer, error) {
	if err := c.Normalize(); err != nil {
		return Answer{}, err
	}
	a, _, err := r.ask(ctx, c)
	return a, err
}

// States says how each check does, and how many pictures each service got
// today.
func (r *Runner) States() (map[string]State, map[string]int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]State{}
	for k, s := range r.state {
		out[k] = s.State
	}
	today := map[string]int{}
	if r.used.Day == r.day() {
		for k, n := range r.used.Count {
			today[k] = n
		}
	}
	return out, today
}

// StateOf finds c in what States returned.
func StateOf(m map[string]State, c Check) State { s := m[checkKey(c)]; s.CheckID = c.ID; return s }

func (r *Runner) day() string { return r.o.Now().Format("2006-01-02") }

// take counts one picture for a service, or refuses it.
func (r *Runner) take(ctx context.Context, s Service) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.day(); r.used.Day != d {
		r.used = usage{Day: d}
	}
	if r.used.Count == nil {
		r.used.Count = map[string]int{}
	}
	if r.used.Count[s.ID] >= s.DailyMax {
		return problem("Today's limit of {count} pictures is used up. Checks go on tomorrow.", "count", strconv.Itoa(s.DailyMax))
	}
	r.used.Count[s.ID]++
	// Kept before it is sent, so a restart does not start counting anew.
	return r.save(ctx, usageKey, r.used)
}

func (r *Runner) service(ctx context.Context, id string) (Service, string, error) {
	services, err := r.Services(ctx)
	if err != nil {
		return Service{}, "", err
	}
	at := slices.IndexFunc(services, func(s Service) bool { return s.ID == id })
	if at < 0 {
		return Service{}, "", problem("Choose an AI provider.")
	}
	s := services[at]
	key, err := r.o.Vault.Get(vaultPrefix + s.ID)
	if err != nil || len(key) == 0 && s.Kind != KindCustom {
		return Service{}, "", problem("Enter the provider's API key.")
	}
	return s, string(key), nil
}

// Picture asks a service about a picture, which counts against its daily
// limit like a check's.
func (r *Runner) Picture(ctx context.Context, service, question string, jpg []byte) (Answer, error) {
	s, key, err := r.service(ctx, service)
	if err != nil {
		return Answer{}, err
	}
	small, err := Prepare(jpg, nil)
	if err != nil {
		return Answer{}, problem("No picture from the camera.")
	}
	if err := r.take(ctx, s); err != nil {
		return Answer{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return r.o.Client.Ask(ctx, s, key, small, question)
}

func (r *Runner) ask(ctx context.Context, c Check) (Answer, []byte, error) {
	s, key, err := r.service(ctx, c.Service)
	if err != nil {
		return Answer{}, nil, err
	}
	var z *zone.Zone
	if c.Zone != "" {
		found, ok := r.o.Zone(ctx, c.DeviceID, c.Channel, c.Zone)
		if !ok { // never the whole picture instead
			return Answer{}, nil, problem("The zone of this check is gone. Nothing is sent.")
		}
		z = &found
	}
	full, err := r.o.Grab(ctx, c.DeviceID, c.Channel)
	if errors.Is(err, ErrGone) {
		return Answer{}, nil, err
	}
	if err != nil {
		return Answer{}, nil, problem("No picture from the camera.")
	}
	jpg, err := Prepare(full, z)
	if err != nil {
		return Answer{}, nil, problem("No picture from the camera.")
	}
	if err := r.take(ctx, s); err != nil {
		return Answer{}, nil, err
	}
	a, err := r.o.Client.Ask(ctx, s, key, jpg, c.Question)
	return a, full, err
}

// Start runs the checks until Stop.
func (r *Runner) Start(ctx context.Context) {
	_ = r.load(ctx, usageKey, &r.used)
	ctx, r.cancel = context.WithCancel(ctx)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		t := time.NewTicker(r.o.Tick)
		defer t.Stop()
		for {
			r.pass(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Stop ends the checks and the events they hold open.
func (r *Runner) Stop() {
	if r.cancel == nil {
		return
	}
	r.cancel()
	r.wg.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range r.state {
		r.close(ctx, s)
	}
}

// hurry makes checks that wait after an error due again.
func (r *Runner) hurry() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.state {
		if s.wait > 0 {
			s.wait, s.next = 0, time.Time{}
		}
	}
}

func (r *Runner) close(ctx context.Context, s *run) {
	if s.event != 0 {
		r.o.End(ctx, s.event, r.o.Now())
		s.event = 0
	}
}

func (r *Runner) pass(ctx context.Context) {
	checks, err := r.Checks(ctx)
	if err != nil {
		return
	}
	paused := r.o.Paused != nil && r.o.Paused(ctx)
	type cam struct {
		dev string
		ch  int
	}
	on := map[cam]bool{}
	for _, c := range checks {
		k := cam{c.DeviceID, c.Channel}
		if _, ok := on[k]; !ok {
			on[k] = r.o.On == nil || r.o.On(ctx, k.dev, k.ch)
		}
	}
	now := r.o.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	live := map[string]bool{}
	for _, c := range checks {
		k := checkKey(c)
		live[k] = true
		s := r.state[k]
		if s == nil {
			s = &run{spec: c}
			r.state[k] = s
		}
		if s.busy {
			continue
		}
		if s.spec != c { // another question: what was known is about the old one
			r.close(ctx, s)
			*s = run{spec: c}
		}
		if paused || !c.Enabled || !on[cam{c.DeviceID, c.Channel}] || !rules.On(c.Schedule, now) {
			r.close(ctx, s)
			continue
		}
		if now.Before(s.next) {
			continue
		}
		select {
		case r.sem <- struct{}{}:
		default:
			continue
		}
		s.busy = true
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			defer func() { <-r.sem }()
			r.one(ctx, c, s)
		}()
	}
	for k, s := range r.state {
		if !live[k] && !s.busy {
			r.close(ctx, s)
			delete(r.state, k)
		}
	}
}

func (r *Runner) one(ctx context.Context, c Check, s *run) {
	at := r.o.Now()
	actx, cancel := context.WithTimeout(ctx, 90*time.Second)
	a, full, err := r.ask(actx, c)
	cancel()
	r.mu.Lock()
	defer r.mu.Unlock()
	s.busy = false
	if ctx.Err() != nil {
		return
	}
	every := time.Duration(c.Every) * time.Second
	s.LastAt, s.next = at, at.Add(every)
	if err != nil {
		s.Answer, s.Reason, s.Error, s.Data = "", "", "", nil
		var p *Problem
		switch {
		case errors.As(err, &p):
			s.Error, s.Data = p.Msg, p.Data
		case errors.Is(err, ErrGone):
			s.Error = "This camera no longer exists."
		default:
			s.Error = "The AI provider gave no answer."
		}
		s.wait = min(max(s.wait*2, every, 30*time.Second), maxBackoff)
		var refused Refused
		if errors.As(err, &refused) || errors.Is(err, ErrGone) {
			s.wait = maxBackoff
		}
		s.next = at.Add(max(s.wait, every))
		r.o.Logger.Warn("ai cloud: check failed", "channel", c.Channel, "service", c.Service, "err", err)
		return
	}
	s.wait, s.Error, s.Data = 0, "", nil
	s.Answer, s.Reason = a.Verdict, a.Reason
	switch {
	case a.Verdict == Yes && s.event == 0:
		s.event = r.o.Begin(ctx, c, full, at)
	case a.Verdict == No:
		r.close(ctx, s)
	}
}
