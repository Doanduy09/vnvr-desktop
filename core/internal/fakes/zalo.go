package fakes

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// Zalo answers like the servers behind Zalo Web, as far as VNVR uses them. It
// is an http.RoundTripper: no request leaves the test.
type Zalo struct {
	mu sync.Mutex
	// UID and Name are of the account that scans the QR code.
	UID, Name string
	// Scan, when set, holds the scan back until it is closed.
	Scan chan struct{}
	// Declined refuses the sign-in on the phone; SignedOut refuses a saved
	// sign-in; Down gives no answer at all; Refuse is the error code of every send.
	Declined, SignedOut, Down bool
	Refuse                    int
	// Friends replaces the two friends of the account.
	Friends []map[string]any
	sent    []ZaloSent
	hosts   []string
	logins  int
	out     bool
}

// ZaloSent is one message that arrived.
type ZaloSent struct {
	To, Text string
	Group    bool
	Picture  []byte
}

// Set changes the fake while it runs.
func (z *Zalo) Set(f func(*Zalo)) { z.mu.Lock(); defer z.mu.Unlock(); f(z) }

// Sent returns the messages so far.
func (z *Zalo) Sent() []ZaloSent {
	z.mu.Lock()
	defer z.mu.Unlock()
	return append([]ZaloSent(nil), z.sent...)
}

// Logins counts how often a sign-in was used to open the account.
func (z *Zalo) Logins() int { z.mu.Lock(); defer z.mu.Unlock(); return z.logins }

// LoggedOut reports whether the account was signed out at Zalo.
func (z *Zalo) LoggedOut() bool { z.mu.Lock(); defer z.mu.Unlock(); return z.out }

// ZaloQR is the picture of the fake's QR code (a PNG of one pixel).
const ZaloQR = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

var zaloSecret = []byte("0123456789abcdef")

func zaloAES(key, b []byte, seal bool) []byte {
	c, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	iv := make([]byte, 16)
	if seal {
		n := 16 - len(b)%16
		b = append(bytes.Clone(b), bytes.Repeat([]byte{byte(n)}, n)...)
		cipher.NewCBCEncrypter(c, iv).CryptBlocks(b, b)
		return b
	}
	b = bytes.Clone(b)
	if len(b) == 0 || len(b)%16 != 0 {
		return nil
	}
	cipher.NewCBCDecrypter(c, iv).CryptBlocks(b, b)
	return b[:len(b)-int(b[len(b)-1])]
}

// zaloKey is the key both sides make from the parameters of a login.
func zaloKey(zcid, ext string) []byte {
	split := func(s string) (even, odd []byte) {
		for i := range len(s) {
			if i%2 == 0 {
				even = append(even, s[i])
			} else {
				odd = append(odd, s[i])
			}
		}
		return
	}
	sum := md5.Sum([]byte(ext))
	n, _ := split(strings.ToUpper(hex.EncodeToString(sum[:])))
	a, o := split(zcid)
	key := append(append([]byte{}, n[:8]...), a[:12]...)
	for i := range 12 {
		key = append(key, o[len(o)-1-i])
	}
	return key
}

func (z *Zalo) RoundTrip(r *http.Request) (*http.Response, error) {
	z.mu.Lock()
	z.hosts = append(z.hosts, r.URL.Host)
	down, scan := z.Down, z.Scan
	z.mu.Unlock()
	if down {
		return nil, errors.New("fake: no network")
	}
	body := []byte{}
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	if strings.HasSuffix(r.URL.Path, "/qr/waiting-scan") && scan != nil {
		select {
		case <-scan:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	h := http.Header{"Content-Type": {"application/json"}}
	status, out := http.StatusOK, z.answer(r, body, h)
	if out == "" {
		status = http.StatusNotFound
	}
	if h.Get("Location") != "" {
		status = http.StatusFound
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
}

func (z *Zalo) sealed(data any) string {
	in, _ := json.Marshal(map[string]any{"error_code": 0, "error_message": "", "data": data})
	out, _ := json.Marshal(map[string]any{"error_code": 0, "error_message": "", "data": base64.StdEncoding.EncodeToString(zaloAES(zaloSecret, in, true))})
	return string(out)
}

func zaloParams(s string) map[string]any {
	b, _ := base64.StdEncoding.DecodeString(s)
	m := map[string]any{}
	_ = json.Unmarshal(zaloAES(zaloSecret, b, false), &m)
	return m
}

func (z *Zalo) answer(r *http.Request, body []byte, h http.Header) string {
	q := r.URL.Query()
	form, _ := url.ParseQuery(string(body))
	plain := func(v any) string {
		b, _ := json.Marshal(map[string]any{"error_code": 0, "error_message": "", "data": v})
		return string(b)
	}
	known := strings.Contains(r.Header.Get("Cookie"), "zpw_sek=good")
	switch r.URL.Host + r.URL.Path {
	case "id.zalo.me/account":
		h.Add("Set-Cookie", "zpsid=start; Domain=zalo.me; Path=/")
		return `<script src="https://stc-zlogin.zdn.vn/main-2.44.1.js"></script>`
	case "id.zalo.me/account/logininfo":
		return plain(map[string]any{})
	case "id.zalo.me/account/authen/qr/generate":
		return plain(map[string]any{"code": "abc", "token": "t", "image": "data:image/png;base64," + ZaloQR, "options": map[string]any{}})
	case "id.zalo.me/account/authen/qr/waiting-scan":
		return plain(map[string]any{"display_name": z.Name, "avatar": ""})
	case "id.zalo.me/account/authen/qr/waiting-confirm":
		if z.Declined {
			return `{"error_code":-13,"error_message":"declined","data":null}`
		}
		return plain(map[string]any{})
	case "id.zalo.me/account/checksession":
		h.Add("Set-Cookie", "zpw_sek=good; Domain=chat.zalo.me; Path=/; Expires=Wed, 18 Mar 2099 10:00:00 GMT; Secure; HttpOnly")
		h.Set("Location", "https://chat.zalo.me/index.html")
		return "moved"
	case "chat.zalo.me/index.html":
		return "<html></html>"
	case "chat.zalo.me/":
		return `<script>__ZaBUNDLENAME__="WEB"</script><script src="https://zalo-chat-static.zadn.vn/v1/default-embed-render.0a1b.js"></script>`
	case "zalo-chat-static.zadn.vn/v1/default-embed-render.0a1b.js":
		return `x={apiVersion:701,apiType:"embed"===__ZaBUNDLENAME__?31:30}`
	case "jr.chat.zalo.me/jr/userinfo":
		return plain(map[string]any{"logged": known, "session_chat_valid": true, "info": map[string]any{"name": z.Name, "avatar": ""}})
	case "wpa.chat.zalo.me/api/login/getServerInfo":
		return plain(map[string]any{"setttings": map[string]any{"features": map[string]any{"sharefile": map[string]any{
			"max_file": 10, "max_size_share_file_v3": 100, "chunk_size_file": 1 << 20, "restricted_ext_file": []string{"exe"}}, "socket": map[string]any{}}}, "extra_ver": map[string]any{}})
	case "wpa.chat.zalo.me/api/login/getLoginInfo":
		if !known || z.SignedOut || q.Get("client_version") != "701" {
			return `{"error_code":102,"error_message":"session expired","data":null}`
		}
		z.logins++
		at := func(host string) []string { return []string{"https://" + host + ".chat.zalo.me"} }
		in, _ := json.Marshal(map[string]any{"error_code": 0, "data": map[string]any{"uid": z.UID, "zpw_enk": base64.StdEncoding.EncodeToString(zaloSecret), "zpw_ws": []string{"wss://ws.chat.zalo.me/"},
			"zpw_service_map_v3": zaloServices(at)}})
		out, _ := json.Marshal(map[string]any{"error_code": 0, "data": base64.StdEncoding.EncodeToString(zaloAES(zaloKey(q.Get("zcid"), q.Get("zcid_ext")), in, true))})
		return string(out)
	case "id.zalo.me/jr/logout-token":
		return plain(map[string]any{"token": "bye"})
	case "id.zalo.me/account/logout":
		z.out = true
		return `<script>listSetSidUrls: ["https://chat.zalo.me/setsid","https://elsewhere.example/setsid"]</script>`
	case "chat.zalo.me/setsid":
		return "ok"
	}
	if z.SignedOut {
		return `{"error_code":102,"error_message":"session expired","data":null}`
	}
	if q.Get("zpw_ver") != "701" {
		return ""
	}
	params := zaloParams(form.Get("params"))
	if p := q.Get("params"); p != "" {
		params = zaloParams(p)
	}
	str := func(k string) string { s, _ := params[k].(string); return s }
	group := strings.Contains(r.URL.Path, "/api/group")
	to := str("toid") + str("grid")
	switch p := r.URL.Path; {
	case strings.HasSuffix(p, "/getfriends"):
		if z.Friends != nil {
			return z.sealed(z.Friends)
		}
		return z.sealed([]map[string]any{{"userId": "1001", "displayName": "Lan Anh", "zaloName": "Lan"}, {"userId": "1002", "displayName": "", "zaloName": "Minh"}})
	case strings.HasSuffix(p, "/group/getlg/v4"):
		return z.sealed(map[string]any{"gridVerMap": map[string]string{"9001": "1"}})
	case strings.HasSuffix(p, "/group/getmg-v2"):
		return z.sealed(map[string]any{"gridInfoMap": map[string]any{"9001": map[string]any{"name": "Gia đình"}}})
	case z.Refuse != 0:
		return fmt.Sprintf(`{"error_code":%d,"error_message":"refused","data":null}`, z.Refuse)
	case strings.HasSuffix(p, "/photo_original/upload"):
		_, mp, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		part, err := multipart.NewReader(bytes.NewReader(body), mp["boundary"]).NextPart()
		if err != nil {
			return ""
		}
		pic, _ := io.ReadAll(part)
		z.sent = append(z.sent, ZaloSent{To: to, Group: group, Picture: pic})
		return z.sealed(map[string]any{"finished": 1, "photoId": "7", "normalUrl": "n", "hdUrl": "h", "thumbUrl": "t", "chunkId": 1, "clientFileId": 1})
	case strings.HasSuffix(p, "/photo_original/send"):
		z.sent[len(z.sent)-1].Text = str("desc")
		return z.sealed(map[string]any{"msgId": 1})
	case strings.HasSuffix(p, "/message/sms"), strings.HasSuffix(p, "/group/sendmsg"):
		z.sent = append(z.sent, ZaloSent{To: to, Text: str("message"), Group: group})
		return z.sealed(map[string]any{"msgId": 1})
	}
	return ""
}

func zaloServices(at func(string) []string) map[string][]string {
	m := map[string][]string{}
	for _, k := range strings.Fields(zaloServiceNames) {
		m[k] = at("tt-" + strings.ReplaceAll(k, "_", "-"))
	}
	return m
}

// zaloServiceNames are the services zca-js looks up.
const zaloServiceNames = `aext alias auto_reply catalog chat conversation file friend friend_board group group_board group_cloud_message group_poll label profile quick_message reaction sticker zimsg `
