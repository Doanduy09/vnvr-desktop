package dh

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blackjid/dahua-p2p/ptcp"
)

// fakeCloud answers the phone app's requests on one socket: main server, P2P
// server, relay service and relay agent. It checks the login as a device does.
type fakeCloud struct {
	mu       sync.Mutex // guards the settings below
	conn     *net.UDPConn
	password string
	reason   string // refuse the channel for this reason
	unknown  bool   // no such device
	pub      string // the device's address
	noRelay  bool
	drop     int // ignore this many channel requests
	requests chan string
	sess     *ptcp.Session
}

const testSalt = "5daf91fc5cfc1be8e081cfb08f792726"

func tag(s, name string) string {
	m := regexp.MustCompile("<" + name + ">([^<]*)</" + name + ">").FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

func newFakeCloud(t *testing.T, password string) *fakeCloud {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeCloud{conn: conn, password: password, requests: make(chan string, 100), sess: ptcp.NewSession()}
	oldServer, oldPort, oldWarm, oldRelay := appServer, appPort, appWarmWait, appRelayWait
	appServer, appPort = "127.0.0.1", conn.LocalAddr().(*net.UDPAddr).Port
	appWarmWait, appRelayWait = 50*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() {
		conn.Close()
		appServer, appPort, appWarmWait, appRelayWait = oldServer, oldPort, oldWarm, oldRelay
	})
	go f.run()
	return f
}

func (f *fakeCloud) run() {
	buf := make([]byte, 65535)
	for {
		n, from, err := f.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if pkt, err := ptcp.ParsePacket(buf[:n]); err == nil {
			if pkt.Body.Type == ptcp.BodyTypeSync {
				_, _ = f.conn.WriteToUDP(f.sess.Send(ptcp.NewSyncBody()).Serialize(), from)
			}
			continue
		}
		f.handle(string(buf[:n]), from)
	}
}

func (f *fakeCloud) handle(req string, from *net.UDPAddr) {
	path := strings.Fields(req)[1]
	cseq := regexp.MustCompile(`CSeq: (-?\d+)`).FindStringSubmatch(req)[1]
	f.requests <- req
	f.mu.Lock()
	defer f.mu.Unlock()
	say := func(code int, status, body string) {
		_, _ = f.conn.WriteToUDP([]byte(fmt.Sprintf("HTTP/1.1 %d %s\r\nCSeq: %s\r\n\r\n%s", code, status, cseq, body)), from)
	}
	self := f.conn.LocalAddr().String()
	switch {
	case path == "/online/stun":
	case strings.HasPrefix(path, "/online/p2psrv/"):
		say(200, "OK", "<body><US>"+self+"</US></body>")
	case strings.HasPrefix(path, "/probe/device/"):
		say(200, "OK", "")
	case strings.HasPrefix(path, "/info/device/"):
		if f.unknown {
			say(404, "Not Found", "")
			return
		}
		plain := []byte(`{"httpport":80,"randsalt":"` + testSalt + `","rtspport":5540}`)
		block, _ := aes.NewCipher(deviceInfoKey)
		enc := make([]byte, len(plain))
		cipher.NewOFB(block, deviceInfoIV).XORKeyStream(enc, plain)
		say(200, "OK", "<body><Info>"+base64.StdEncoding.EncodeToString(enc)+"</Info></body>")
	case strings.HasSuffix(path, "/p2p-channel"):
		if f.drop > 0 {
			f.drop--
			return
		}
		say(100, "Trying", "")
		key := GetDeviceKey("admin", f.password, testSalt)
		nonce, _ := strconv.Atoi(tag(req, "Nonce"))
		want := GetDeviceAuth("admin", key, nonce, testSalt, tag(req, "LocalAddr"))
		reason := f.reason
		if reason == "" && tag(want, "DevAuth") != tag(req, "DevAuth") {
			reason = "DevPwd_InvalidDigest"
		}
		if reason != "" {
			say(403, "Forbidden", "<body><ErrCode>4</ErrCode><Error>"+reason+"</Error></body>")
			return
		}
		local, _ := EncryptAddr(key, -7, f.pub)
		say(200, "Server Nat Info!", "<body><LocalAddr>"+local+"</LocalAddr><Nonce>-7</Nonce><PubAddr>"+f.pub+"</PubAddr></body>")
	case path == "/online/relay" && !f.noRelay:
		say(200, "OK", "<body><Address>"+self+"</Address></body>")
	case path == "/relay/agent":
		say(200, "OK", "<body><Token>tok</Token><Agent>"+self+"</Agent></body>")
	case strings.HasPrefix(path, "/relay/start/"), strings.HasSuffix(path, "/relay-channel"):
		say(200, "OK", "")
	}
}

// set changes the cloud between handshakes.
func (f *fakeCloud) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func appOpts(password string) HandshakeOptions {
	return HandshakeOptions{Serial: "ABCD1234EFGH5678", Timeout: 2 * time.Second, DeviceUsername: "admin", DevicePassword: password, App: true}
}

// TestAppDirect: the login is accepted and the device answers the punch; the
// requests have the phone app's shape.
func TestAppDirect(t *testing.T) {
	shortTimings(t)
	f := newFakeCloud(t, "right")
	device := newFakePeer(t)
	device.answerSTUN = true
	device.start()
	f.set(func() { f.pub, f.drop = device.addr(), 1 }) // the first channel request is lost

	r, err := Handshake(appOpts("right"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Client.Close()
	if r.Relayed || r.RTSPPort != 5540 {
		t.Fatalf("relayed %t, port %d", r.Relayed, r.RTSPPort)
	}
	if _, sign, _ := device.state(); sign != nil {
		t.Fatal("a sign was sent; the phone app sends none")
	}
	var channels []string
	for len(f.requests) > 0 {
		req := <-f.requests
		if strings.Contains(req, "ABCD") && !strings.HasPrefix(req, "NF") {
			t.Fatalf("verb: %.30s", req)
		}
		if strings.Contains(req, "/p2p-channel") {
			channels = append(channels, req)
		}
	}
	if len(channels) != 2 {
		t.Fatalf("%d channel requests, want the lost one and one more", len(channels))
	}
	shape := regexp.MustCompile(`(?s)^NFPOST \S+ HTTP/1\.1\r\nX-Version: .*\r\nX-Sversion: .*\r\nx-pcs-request-id: [0-9a-f]{32}\r\nX-ToUType: .*\r\nCSeq: -?\d+\r\nAuthorization: WSSE .*\r\nX-WSSE: .*Created="[^"]*[+-]\d\d:\d\d"\r\nContent-Type: \r\nContent-Length: \d+\r\n\r\n<body>`)
	id := regexp.MustCompile(`x-pcs-request-id: \S+|CSeq: \S+`)
	for _, c := range channels {
		if !shape.MatchString(c) {
			t.Fatalf("shape:\n%s", c)
		}
		if fmt.Sprint(id.FindAllString(c, -1)) != fmt.Sprint(id.FindAllString(channels[0], -1)) {
			t.Fatal("the repeated request has another identity")
		}
		if strings.Contains(c, "right") {
			t.Fatal("the password is in the request")
		}
	}
	if tag(channels[0], "Nonce") == tag(channels[1], "Nonce") {
		t.Fatal("the nonce was used twice")
	}
}

// TestAppRelay: no answer to the punch, so the relay agent carries it.
func TestAppRelay(t *testing.T) {
	shortTimings(t)
	f := newFakeCloud(t, "right")
	device := newFakePeer(t)
	device.silent = true
	device.start()
	f.set(func() { f.pub = device.addr() })
	r, err := Handshake(appOpts("right"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Client.Close()
	if !r.Relayed {
		t.Fatal("not relayed")
	}

	f.set(func() { f.noRelay = true })
	if _, err := Handshake(appOpts("right")); !errors.Is(err, ErrRelayFailed) || errors.Is(err, ErrAuthenticationFailed) {
		t.Fatalf("no relay: %v", err)
	}
}

// TestAppRefused: the device's reason reaches the caller, one login is sent,
// and nothing but a plain word is let through.
func TestAppRefused(t *testing.T) {
	shortTimings(t)
	f := newFakeCloud(t, "right")
	f.set(func() { f.pub = "127.0.0.1:9" })
	for _, c := range []struct{ password, reason, want string }{
		{"wrong", "", "DevPwd_InvalidDigest"},
		{"right", "DevPwd_InvalidSalt", "DevPwd_InvalidSalt"},
		{"right", "serial 192.168.1.2", ""},
	} {
		f.set(func() { f.reason = c.reason })
		var steps []string
		o := appOpts(c.password)
		o.Trace = func(s string, v ...any) { steps = append(steps, fmt.Sprintf(s, v...)) }
		_, err := Handshake(o)
		var r *RefusedError
		if !errors.As(err, &r) || r.Reason != c.want || !r.LoginSent || !errors.Is(err, ErrAuthenticationFailed) {
			t.Fatalf("%v: %v", c, err)
		}
		if all := strings.Join(steps, "\n"); !strings.Contains(all, "login sent") || strings.Contains(all, "192.168") {
			t.Fatalf("steps:\n%s", all)
		}
	}
	n := 0
	for len(f.requests) > 0 {
		if strings.Contains(<-f.requests, "/p2p-channel") {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("%d logins sent for 3 handshakes", n)
	}

	f.set(func() { f.unknown = true })
	if _, err := Handshake(appOpts("right")); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := Handshake(appOpts("")); !errors.Is(err, ErrAuthenticationFailed) {
		t.Fatalf("no password: %v", err)
	}
}

func TestDeviceNonceFitsSigned32(t *testing.T) {
	for range 1000 {
		if n := GetDeviceNonce(); n < 0 || n > 1<<31-1 {
			t.Fatal(n)
		}
	}
}
