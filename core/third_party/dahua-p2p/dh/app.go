package dh

import (
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/blackjid/dahua-p2p/ptcp"
)

// VNVR fork: the way the vendor's current phone app (DMSS) asks.
//
// Handshake speaks as the older PC client. Some devices with 2024 and later
// firmware refuse that with 403 although the password is right, and the older
// cloud identity does not know devices that were set up in the phone app. The
// phone app's requests differ in the cloud host and identity, the verbs, the
// headers and their order, the CSeq, the time format and the channel body. The
// login itself (DevAuth) is computed the same way.
//
// Learned from undervolter/dh-fwd (MIT) and rajpdus/cammob. The identity is a
// constant of the public app, like the one in protocol.go; the vendor may
// change it at any time.
const (
	appUser     = "793k5zdi4dd5f037sooag8yo_dolynkc"
	appUserKey  = "ef8hatgmcuk4qamgg4fxx19x33s9q1xy"
	appVersion  = "6.7.15"
	appSVersion = "1.1.0"
	appClient   = "Client/Dmss_Android"
)

// Variables so tests can point them at a fake cloud and shorten the waits.
var (
	appServer = "p2p.dolynkcloud.com"
	appPort   = 8800

	// appWarmWait bounds the first probe, which needs no answer.
	appWarmWait = time.Second
	// appRelayWait bounds each question to the relay service, which does not
	// always answer this identity.
	appRelayWait = 2 * time.Second
)

// appCSeq draws a CSeq: a random signed number, as the phone app does.
func appCSeq() string {
	return strconv.Itoa(int(int32(binary.BigEndian.Uint32(RandomBytes(4)))))
}

// appRequest writes one request the way the phone app does. The order of the
// headers matters: with the older order the cloud refused a right login.
func appRequest(path, body, cseq, requestID string) []byte {
	method := "NFGET"
	if body != "" {
		method = "NFPOST"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\nX-Version: %s\r\nX-Sversion: %s\r\n", method, path, appVersion, appSVersion)
	if requestID != "" {
		fmt.Fprintf(&b, "x-pcs-request-id: %s\r\n", requestID)
	}
	created := time.Now().Format("2006-01-02T15:04:05-07:00")
	fmt.Fprintf(&b, "X-ToUType: %s\r\nCSeq: %s\r\nAuthorization: %s\r\n", appClient, cseq, wsse(appUser, appUserKey, appCSeq(), created))
	if body != "" {
		fmt.Fprintf(&b, "Content-Type: \r\nContent-Length: %d\r\n", len(body))
	}
	b.WriteString("\r\n" + body)
	return []byte(b.String())
}

// egressIP is the address this machine sends from to reach the client's peer.
func (c *UDPClient) egressIP() string {
	conn, err := net.DialUDP("udp4", nil, c.raddr)
	if err != nil {
		return "127.0.0.1"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

// handshakeApp is Handshake in the phone app's way. The direct path is tried
// first and needs no relay agent; the relay is asked for only when it fails.
func handshakeApp(opts HandshakeOptions) (result *HandshakeResult, err error) {
	if opts.DeviceUsername == "" || opts.DevicePassword == "" {
		return nil, &RefusedError{}
	}
	var open []*UDPClient
	defer func() {
		for _, c := range open {
			if result == nil || c != result.Client {
				c.Close()
			}
		}
	}()
	client := func(host string, port, localPort int) (*UDPClient, error) {
		c, err := NewUDPClientPort(opts.Timeout, localPort)
		if err != nil {
			return nil, err
		}
		c.app = true
		open = append(open, c)
		return c, c.Connect(host, port)
	}

	opts.trace("step 1: asking the way the phone app does")
	main, err := client(appServer, appPort, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to main server: %w", err)
	}
	warm := fmt.Sprintf("NFGET /online/stun HTTP/1.1\r\nX-ToUType: %s\r\nCSeq: %s\r\n\r\n", appClient, appCSeq())
	if err := main.Send([]byte(warm)); err != nil {
		return nil, fmt.Errorf("failed to probe the cloud: %w", err)
	}
	_, _ = main.ReadRaw(appWarmWait)

	online, err := main.Ask("/online/p2psrv/"+opts.Serial, "")
	if err != nil {
		return nil, fmt.Errorf("failed to get p2psrv: %w", err)
	}
	if online.Code != 200 {
		opts.trace("step 1: the service answered %d", online.Code)
	}
	if online.Body["body/US"] == "" {
		return nil, ErrDeviceNotFound
	}
	host, port, err := splitHostPort(online.Body["body/US"])
	if err != nil {
		return nil, fmt.Errorf("invalid P2P server address: %w", err)
	}
	p2p, err := client(host, port, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to p2p server: %w", err)
	}
	if _, err := p2p.Ask("/probe/device/"+opts.Serial, ""); err != nil {
		return nil, fmt.Errorf("failed to probe device: %w", err)
	}
	infoResp, err := p2p.Ask("/info/device/"+opts.Serial, "")
	if err != nil {
		return nil, fmt.Errorf("failed to read device info response: %w", err)
	}
	opts.trace("step 1: device info answered %d", infoResp.Code)
	if infoResp.Code == 404 {
		return nil, ErrDeviceNotFound
	}
	info, err := DecryptDeviceInfo(infoResp.Body["body/Info"])
	if err != nil {
		return nil, fmt.Errorf("device info: %w", err)
	}
	if info.RandSalt == "" {
		opts.trace("step 4: login not sent, the device gave no salt for it")
		return nil, &RefusedError{}
	}

	// The channel. A datagram that gets no answer at all is sent again as the
	// same request with fresh crypto.
	device, err := client(appServer, appPort, opts.P2PPort)
	if err != nil {
		return nil, fmt.Errorf("failed to connect device client: %w", err)
	}
	cid := RandomBytes(8)
	key := GetDeviceKey(opts.DeviceUsername, opts.DevicePassword, info.RandSalt)
	ip := device.egressIP()
	laddr := fmt.Sprintf("%s,%s:%d", ip, ip, device.LocalPort())
	cseq, requestID, clientID := appCSeq(), fmt.Sprintf("%x", RandomBytes(16)), fmt.Sprintf("%x:554", RandomBytes(16))
	send := func() error {
		nonce := GetDeviceNonce()
		enc, err := EncryptAddr(key, nonce, laddr)
		if err != nil {
			return err
		}
		body := fmt.Sprintf("<body>%s<Identify>%s</Identify><IpEncrptV2>true</IpEncrptV2><NatValueT>0</NatValueT><version>%s</version><sVersion>%s</sVersion><LocalAddr>%s</LocalAddr><Pid>0</Pid><ClientId>%s</ClientId></body>",
			GetDeviceAuth(opts.DeviceUsername, key, nonce, info.RandSalt, enc), formatIdentify(cid), appVersion, appSVersion, enc, clientID)
		return device.Send(appRequest(fmt.Sprintf("/device/%s/p2p-channel", opts.Serial), body, cseq, requestID))
	}
	opts.trace("step 4: requesting P2P channel from device, login sent (phone app)")
	channel, err := askChannel(device, send, opts.Timeout)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read p2p channel response: %w", ErrNoAnswerToLogin, err)
	}
	if err := channelError(channel, true, opts); err != nil {
		return nil, err
	}
	pub, local := channel.Body["body/PubAddr"], channel.Body["body/LocalAddr"]
	if n, err := strconv.Atoi(channel.Body["body/Nonce"]); err == nil {
		if dec, err := DecryptAddr(key, n, local); err == nil {
			local = dec
		}
	}
	// Several addresses may come, the one with the port last.
	local = local[strings.LastIndexByte(local, ',')+1:]
	if _, _, err := splitHostPort(local); err != nil {
		local = ""
	}

	directErr := fmt.Errorf("skipped: it failed on this network before")
	if !opts.SkipDirect {
		opts.trace("step 12: attempting direct connection")
		var s *ptcp.Session
		if s, directErr = directApp(device, cid, pub, local, opts); directErr == nil {
			return &HandshakeResult{Client: device, Session: s, RTSPPort: rtspPortOf(info)}, nil
		}
	}
	opts.trace("step 13: direct path failed, using the vendor relay")
	s, err := relayApp(main, opts, key, info.RandSalt)
	if err != nil {
		return nil, fmt.Errorf("direct P2P failed: %w; %w: %w", directErr, ErrRelayFailed, err)
	}
	return &HandshakeResult{Client: main, Session: s, RTSPPort: rtspPortOf(info), Relayed: true}, nil
}

// askChannel sends the channel request and waits for its final answer. Once
// the cloud has said anything ("100 Trying") the request is not sent again.
func askChannel(c *UDPClient, send func() error, timeout time.Duration) (*Response, error) {
	deadline := time.Now().Add(timeout)
	heard := false
	for tries := 1; ; tries++ {
		if err := send(); err != nil {
			return nil, err
		}
		resend := time.Now().Add(2 * askResend)
		for {
			until := deadline
			if !heard && tries < 3 && resend.Before(deadline) {
				until = resend
			}
			left := time.Until(until)
			if left <= 0 {
				if until.Equal(deadline) {
					return nil, ErrTimeout
				}
				break
			}
			data, err := c.Recv(left)
			if err != nil {
				if isTimeout(err) {
					continue
				}
				return nil, err
			}
			resp, err := ParseResponse(string(data))
			if err != nil {
				continue
			}
			heard = true
			if resp.Code != 100 {
				return resp, nil
			}
		}
	}
}

func directApp(c *UDPClient, cid []byte, pub, local string, opts HandshakeOptions) (*ptcp.Session, error) {
	host, port, err := splitHostPort(pub)
	if err != nil {
		return nil, fmt.Errorf("invalid device address: %w", err)
	}
	if err := c.Connect(host, port); err != nil {
		return nil, err
	}
	// No sign: the phone app starts the session with the SYNC alone.
	return performDirectHandshake(c, cid, pub, local, nil, opts)
}

// relayApp opens the session through the vendor's relay agent.
func relayApp(c *UDPClient, opts HandshakeOptions, key []byte, salt string) (*ptcp.Session, error) {
	ask := *c // the same socket with a shorter wait
	ask.timeout = appRelayWait
	relay, err := ask.Ask("/online/relay", "")
	if err != nil {
		return nil, fmt.Errorf("relay lookup: %w", err)
	}
	host, port, err := splitHostPort(relay.Body["body/Address"])
	if err != nil {
		return nil, fmt.Errorf("relay lookup: %w", err)
	}
	if err := ask.Connect(host, port); err != nil {
		return nil, err
	}
	agent, err := ask.Ask("/relay/agent", "")
	if err != nil {
		return nil, fmt.Errorf("relay agent: %w", err)
	}
	addr, token := agent.Body["body/Agent"], agent.Body["body/Token"]
	host, port, err = splitHostPort(addr)
	if err != nil || token == "" {
		return nil, fmt.Errorf("relay agent: %w", ErrInvalidResponse)
	}
	if err := c.Connect(host, port); err != nil {
		return nil, err
	}
	if err := c.Request("/relay/start/"+token, "<body><Client>:0</Client></body>"); err != nil {
		return nil, err
	}
	if _, err := c.ReadRaw(appRelayWait); err != nil {
		return nil, fmt.Errorf("relay start: %w", err)
	}

	// A nonce of its own: newer firmware refuses one it has seen.
	auth := GetDeviceAuth(opts.DeviceUsername, key, GetDeviceNonce(), salt, "")
	if err := c.Connect(appServer, appPort); err != nil {
		return nil, err
	}
	if err := c.Request(fmt.Sprintf("/device/%s/relay-channel", opts.Serial), fmt.Sprintf("<body>%s<agentAddr>%s</agentAddr></body>", auth, addr)); err != nil {
		return nil, err
	}
	if err := c.Connect(host, port); err != nil {
		return nil, err
	}
	// The agent says when the device has joined.
	if _, err := c.ReadRaw(opts.Timeout); err != nil {
		return nil, fmt.Errorf("the device did not join the relay: %w", err)
	}
	s := ptcp.NewSession()
	if err := syncSession(c, s, opts.Timeout); err != nil {
		return nil, err
	}
	return s, nil
}

func rtspPortOf(info *DeviceInfo) uint32 {
	if info.RTSPPort > 0 && info.RTSPPort <= 65535 {
		return uint32(info.RTSPPort)
	}
	return 554
}
