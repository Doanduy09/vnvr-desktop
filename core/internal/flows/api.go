package flows

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Values of Cfg.Body on an API block.
const (
	BodyJSON  = "json"  // Raw
	BodyText  = "text"  // Raw
	BodyForm  = "form"  // Fields
	BodyMulti = "multi" // Fields, and the picture as a file
)

// Values of Cfg.Auth on an API block.
const (
	AuthBearer = "bearer" // Secret
	AuthBasic  = "basic"  // User and Secret
)

// Pair is a parameter, a header or a form field.
type Pair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Request is what an API block sends, filled in.
type Request struct {
	Method string
	URL    string
	Header http.Header
	Body   []byte
	// Limited: ctx ends when the user's time for it is up.
	Limited bool
	// SelfSigned: the certificate is not checked, on a private network.
	SelfSigned bool
}

// Reply is what the other system answered.
type Reply struct {
	Status int
	Body   []byte
}

// Translated in the UI (ai-message-keys.ts).
var (
	errAnswer = errors.New("The other system answered with an error.")
	errJSON   = errors.New("The JSON to send is not valid.")
)

const (
	maxPairs = 50
	maxRaw   = 20000
	maxReply = 4000 // characters kept of an answer
)

var (
	// {reply.data.0.name} is one value inside a JSON answer.
	tokenRE = regexp.MustCompile(`\{(camera|time|person|plate|answer|status|picture|(?:reply|data)(?:\.[^{}"\\\r\n]{1,200})?)\}`)
	// headerRE is a header name (RFC 9110 token).
	headerRE = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")
)

func pairs(ls ...[]Pair) (out []Pair) {
	for _, l := range ls {
		out = append(out, l...)
	}
	return
}

func (c *Cfg) checkAPI() error {
	if c.Method == "" {
		c.Method = http.MethodGet
	}
	if !oneOf(c.Method, http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete) ||
		!oneOf(c.Body, "", BodyJSON, BodyText, BodyForm, BodyMulti) || !oneOf(c.Auth, "", AuthBearer, AuthBasic) {
		return bad("request")
	}
	if len(c.Raw) > maxRaw || len(c.User) > MaxText || len(c.Secret) > 8192 || len(c.Pick) > MaxText || strings.ContainsAny(c.User+c.Secret, "\r\n") {
		return bad("too much in one request")
	}
	for _, l := range [][]Pair{c.Query, c.Headers, c.Fields} {
		if len(l) > maxPairs {
			return bad("too many values")
		}
		for _, p := range l {
			if len(p.Name) > 200 || len(p.Value) > 8192 {
				return bad("value too long")
			}
		}
	}
	for _, p := range c.Headers {
		if p.Name != "" && !headerRE.MatchString(p.Name) || strings.ContainsAny(p.Value, "\r\n") {
			return bad("header")
		}
	}
	return nil
}

// sendsBody: a GET carries none.
func (c *Cfg) sendsBody() bool { return c.Method != http.MethodGet && c.Body != "" }

// badJSON reports whether Raw cannot be JSON whatever the values are.
func (c *Cfg) badJSON() bool {
	return c.sendsBody() && c.Body == BodyJSON && !json.Valid([]byte(tokenRE.ReplaceAllString(c.Raw, "0")))
}

// texts are the parts of a block that may hold {plate} and the others.
func (n *Node) texts() string {
	c := &n.Cfg
	switch n.Type {
	case API:
		l := []string{c.URL}
		ps := pairs(c.Query, c.Headers)
		if c.sendsBody() {
			if oneOf(c.Body, BodyJSON, BodyText) {
				l = append(l, c.Raw)
			} else {
				ps = pairs(ps, c.Fields)
			}
		}
		for _, p := range ps {
			l = append(l, p.Value)
		}
		return strings.Join(l, "\n")
	case Python:
		l := []string{}
		for _, p := range c.Fields {
			l = append(l, p.Value)
		}
		return strings.Join(l, "\n")
	case Cond:
		return "{" + c.Left + "}"
	}
	if blocks[n.Type].action {
		return c.Text
	}
	return ""
}

// fill puts the values in, each passed through esc.
func fill(s string, vals map[string]string, esc func(string) string) string {
	return tokenRE.ReplaceAllStringFunc(s, func(k string) string { return esc(valueOf(vals, k[1:len(k)-1])) })
}

// whole is the key in the values of a run of all that reply or data was,
// before Pick; paths start there.
func whole(k string) string { return k + "." }

func valueOf(vals map[string]string, k string) string {
	if name, path, ok := strings.Cut(k, "."); ok {
		return picked([]byte(vals[whole(name)]), path)
	}
	return vals[k]
}

// fillJSON puts the values into JSON text. Between quotes they are text;
// without quotes they keep their type: numbers, true, lists and objects of an
// answer as they are, null for what is not known.
func fillJSON(s string, vals map[string]string) string {
	var b strings.Builder
	quoted, from := false, 0
	for _, m := range tokenRE.FindAllStringIndex(s, -1) {
		for i := from; i < m[0]; i++ {
			switch s[i] {
			case '\\':
				if quoted {
					i++
				}
			case '"':
				quoted = !quoted
			}
		}
		b.WriteString(s[from:m[0]])
		k := s[m[0]+1 : m[1]-1]
		if quoted {
			b.WriteString(inJSON(valueOf(vals, k)))
		} else {
			b.WriteString(bareJSON(vals, k))
		}
		from = m[1]
	}
	b.WriteString(s[from:])
	return b.String()
}

func bareJSON(vals map[string]string, k string) string {
	name, path, deep := strings.Cut(k, ".")
	if deep {
		v, _ := dig([]byte(vals[whole(name)]), path)
		b, _ := json.Marshal(v)
		return string(b)
	}
	v := vals[k]
	if v == "" {
		return "null"
	}
	if oneOf(name, "reply", "data", "status") && json.Valid([]byte(v)) {
		return v
	}
	return `"` + inJSON(v) + `"`
}

// typed is a text with the values in it, or the value itself, a number or a
// list as it is, when the text is nothing but that.
func typed(s string, vals map[string]string) any {
	s = strings.TrimSpace(s)
	if tokenRE.FindString(s) != s || s == "" {
		return fill(s, vals, plain)
	}
	var v any
	_ = json.Unmarshal([]byte(bareJSON(vals, s[1:len(s)-1])), &v)
	return v
}

func plain(s string) string { return s }
func inJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}
func inHeader(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// request is the block's request with the values of a run in it.
func (c *Cfg) request(vals map[string]string, jpg []byte) (Request, error) {
	q := Request{Method: c.Method, Header: http.Header{}}
	// Escaped, so a value cannot become another path or parameter.
	u, err := url.Parse(fill(strings.TrimSpace(c.URL), vals, url.PathEscape))
	if err != nil {
		return q, errors.New("The address must start with http:// or https://.")
	}
	if len(c.Query) > 0 {
		add := url.Values{}
		for _, p := range c.Query {
			if p.Name != "" {
				add.Add(p.Name, fill(p.Value, vals, plain))
			}
		}
		if s := add.Encode(); s != "" {
			u.RawQuery = strings.TrimPrefix(u.RawQuery+"&"+s, "&")
		}
	}
	q.URL = u.String()
	if c.sendsBody() {
		typ := ""
		switch c.Body {
		case BodyJSON:
			with := map[string]string{"picture": base64.StdEncoding.EncodeToString(jpg)}
			for k, v := range vals {
				with[k] = v
			}
			q.Body, typ = []byte(fillJSON(c.Raw, with)), "application/json"
			if !json.Valid(q.Body) {
				return q, errJSON
			}
		case BodyText:
			q.Body, typ = []byte(fill(c.Raw, vals, plain)), "text/plain; charset=utf-8"
		case BodyForm:
			f := url.Values{}
			for _, p := range c.Fields {
				if p.Name != "" {
					f.Add(p.Name, fill(p.Value, vals, plain))
				}
			}
			q.Body, typ = []byte(f.Encode()), "application/x-www-form-urlencoded"
		case BodyMulti:
			var b bytes.Buffer
			w := multipart.NewWriter(&b)
			for _, p := range c.Fields {
				if p.Name != "" {
					_ = w.WriteField(p.Name, fill(p.Value, vals, plain))
				}
			}
			if len(jpg) > 0 {
				if f, err := w.CreateFormFile("picture", "picture.jpg"); err == nil {
					_, _ = f.Write(jpg)
				}
			}
			_ = w.Close()
			q.Body, typ = b.Bytes(), w.FormDataContentType()
		}
		q.Header.Set("Content-Type", typ)
	}
	switch c.Auth {
	case AuthBearer:
		q.Header.Set("Authorization", "Bearer "+c.Secret)
	case AuthBasic:
		q.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.User+":"+c.Secret)))
	}
	for _, p := range c.Headers {
		if p.Name != "" {
			q.Header.Set(p.Name, inHeader(fill(p.Value, vals, plain)))
		}
	}
	return q, nil
}

// picked is the value at path ("data.0.name") of a JSON answer, or the whole
// answer when there is no path; "" when it is not there.
func picked(body []byte, path string) string {
	out := strings.TrimSpace(strings.ToValidUTF8(string(body), ""))
	if path = strings.TrimSpace(path); path != "" {
		v, _ := dig(body, path)
		switch x := v.(type) {
		case nil:
			return ""
		case string:
			out = x
		default:
			b, _ := json.Marshal(x)
			out = string(b)
		}
	}
	if r := []rune(out); len(r) > maxReply {
		out = string(r[:maxReply])
	}
	return out
}

// dig finds the value at path in a JSON text. A name may itself hold dots.
func dig(body []byte, path string) (any, bool) {
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil, false
	}
	keys := strings.Split(path, ".")
	for len(keys) > 0 {
		used := 1
		switch x := v.(type) {
		case map[string]any:
			for ; used <= len(keys); used++ {
				if y, ok := x[strings.Join(keys[:used], ".")]; ok {
					v = y
					break
				}
			}
			if used > len(keys) {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(keys[0])
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		default:
			return nil, false
		}
		keys = keys[used:]
	}
	return v, true
}

func samples(vals map[string]string) map[string]string {
	v := map[string]string{}
	for k, x := range vals {
		v[k] = x
		if oneOf(k, "reply", "data") {
			v[whole(k)] = x
		}
	}
	return v
}

// Fill is the request of an API block with sample values in it: tokens by
// name, reply and data as they came.
func (c *Cfg) Fill(vals map[string]string, jpg []byte) (Request, error) {
	q, err := c.request(samples(vals), jpg)
	q.Limited, q.SelfSigned = c.Limit > 0, c.SelfSigned
	return q, err
}

// CheckAPI checks the settings of an API block on its own.
func (c *Cfg) CheckAPI() error { return c.check(API) }

// UsesPicture reports whether the request carries the picture.
func (c *Cfg) UsesPicture() bool { return c.usesPicture() }

// usesPicture reports whether the request carries the picture.
func (c *Cfg) usesPicture() bool {
	return c.sendsBody() && (c.Body == BodyMulti && c.Picture || c.Body == BodyJSON && strings.Contains(c.Raw, "{picture}"))
}

// api calls the other system: Yes when it answered 2xx, else No.
func (r *runner) api(ctx context.Context, n *Node, st *state) (port, note string, err error) {
	c := &n.Cfg
	st.reply, st.status, st.body = "", "", ""
	var jpg []byte
	if c.usesPicture() {
		if jpg, err = r.picture(ctx, st); err != nil {
			return No, "", err
		}
	}
	q, err := c.request(r.values(st), jpg)
	if err != nil {
		return No, "", err
	}
	q.Limited, q.SelfSigned = c.Limit > 0, c.SelfSigned
	a, err := r.e.o.Deps.API(ctx, q)
	if err != nil {
		return No, "", err
	}
	st.status, st.reply, st.body = strconv.Itoa(a.Status), picked(a.Body, c.Pick), string(a.Body)
	note = "HTTP " + st.status
	if a.Status < 200 || a.Status > 299 {
		return No, note, errAnswer
	}
	return Yes, note, nil
}

// values are what the run knows, by token.
func (r *runner) values(st *state) map[string]string {
	return map[string]string{"camera": r.camera, "time": r.ev.At.Local().Format("15:04"), "person": st.person, "plate": st.plate,
		"answer": st.answer, "reply": st.reply, "status": st.status, "data": st.data,
		whole("reply"): st.body, whole("data"): string(r.ev.Body)}
}

// Values of Cfg.Op on a Cond block.
const (
	OpIs     = "is"
	OpNot    = "not"
	OpHas    = "has"
	OpHasNot = "hasnot"
	OpMore   = "more"
	OpLess   = "less"
	OpEmpty  = "empty"
	OpFilled = "filled"
)

// holds compares a value, whatever the case of its letters.
func (c *Cfg) holds(v string) bool {
	tidy := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	if c.Left == "plate" { // "51F-123.45" is "51f12345"
		tidy = func(s string) string {
			return strings.Map(func(r rune) rune {
				if unicode.IsLetter(r) || unicode.IsDigit(r) {
					return unicode.ToLower(r)
				}
				return -1
			}, s)
		}
	}
	a, b := tidy(v), tidy(c.Value)
	switch c.Op {
	case OpIs:
		return a == b
	case OpNot:
		return a != b
	case OpHas:
		return strings.Contains(a, b)
	case OpHasNot:
		return !strings.Contains(a, b)
	case OpEmpty:
		return a == ""
	case OpFilled:
		return a != ""
	}
	x, err1 := number(v)
	y, err2 := number(c.Value)
	if err1 != nil || err2 != nil {
		return false
	}
	return c.Op == OpMore && x > y || c.Op == OpLess && x < y
}

func number(s string) (float64, error) {
	return strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
}
