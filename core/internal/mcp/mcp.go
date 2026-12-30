// Package mcp lets agents (Model Context Protocol, Streamable HTTP) and smart
// homes (plain HTTP with JSON) use a few tools of this computer. It knows the
// protocol only: who may call and what a tool does is the Backend's.
//
// There are no sessions and no streams: every request carries its key and gets
// one JSON answer. Protocol 2026-07-28 and the ones with an initialize
// handshake (2025-03-26 to 2025-11-25) are spoken.
package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const (
	modern  = "2026-07-28"
	maxBody = 64 << 10
	metaVer = "io.modelcontextprotocol/protocolVersion"
	metaCap = "io.modelcontextprotocol/clientCapabilities"
)

// old versions begin with initialize; newest first.
var old = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// Tool is something a caller may do.
type Tool struct {
	Name, Title, Description string
	// Args are the arguments by name; Required those that must be there.
	Args     map[string]Arg
	Required []string
	// Changes: it does something, and is not only looked at.
	Changes bool
}

// Arg is an argument: Type is "string", "integer", "number" or "boolean".
type Arg struct {
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Minimum     *float64 `json:"minimum,omitempty"`
	Maximum     *float64 `json:"maximum,omitempty"`
}

// Out is what a tool gives: Data (a JSON object) or a picture.
type Out struct {
	Data    any
	Picture []byte
	Mime    string
}

// Problem is an error whose words may be shown to the caller.
type Problem string

func (p Problem) Error() string { return string(p) }

var (
	// ErrNoTool: there is no such tool for this caller.
	ErrNoTool = errors.New("no such tool")
	// ErrBusy: the caller asks too much.
	ErrBusy = errors.New("too many requests")
	// ErrKey: no such key.
	ErrKey = errors.New("wrong key")
)

// Caller may use some tools.
type Caller interface {
	Tools() []Tool
	// Call runs one of Tools; args is a JSON object with the arguments named
	// in the tool, of their types.
	Call(ctx context.Context, tool string, args json.RawMessage) (Out, error)
}

// Server answers /mcp and /api/v1/<tool>.
type Server struct {
	// Who finds the caller of a key: ErrKey or ErrBusy when refused.
	Who func(key, remote string) (Caller, error)
	// Version of the app.
	Version string
	// Instructions tell an agent what this is.
	Instructions string
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type fault struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func plainFail(w http.ResponseWriter, status int, why string) {
	write(w, status, map[string]any{"error": why})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Browsers name the page a request comes from. No web page has business
	// here, and one must not reach this computer through the user's browser.
	if q.Header.Get("Origin") != "" {
		plainFail(w, http.StatusForbidden, "not for web pages")
		return
	}
	tool, api := strings.CutPrefix(q.URL.Path, "/api/v1/")
	if q.URL.Path != "/mcp" && !api {
		plainFail(w, http.StatusNotFound, "not found")
		return
	}
	who, err := s.Who(key(q), q.RemoteAddr)
	switch {
	case errors.Is(err, ErrBusy):
		w.Header().Set("Retry-After", "60")
		plainFail(w, http.StatusTooManyRequests, "too many requests")
		return
	case err != nil:
		w.Header().Set("WWW-Authenticate", "Bearer")
		plainFail(w, http.StatusUnauthorized, "a valid key is needed: Authorization: Bearer <key>")
		return
	}
	if api {
		s.api(w, q, who, tool)
		return
	}
	if q.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		plainFail(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	s.mcp(w, q, who)
}

// key is the bearer token, or the password of a program that only knows user
// names and passwords. Never one in the address, which ends up in logs.
func key(q *http.Request) string {
	if kind, k, ok := strings.Cut(q.Header.Get("Authorization"), " "); ok && strings.EqualFold(kind, "Bearer") {
		return strings.TrimSpace(k)
	}
	_, p, _ := q.BasicAuth()
	return p
}

func isJSON(q *http.Request) bool {
	t, _, err := mime.ParseMediaType(q.Header.Get("Content-Type"))
	return err == nil && t == "application/json"
}

// ---- MCP ----

func (s *Server) mcp(w http.ResponseWriter, q *http.Request, who Caller) {
	fail := func(status int, id json.RawMessage, f fault) {
		m := map[string]any{"jsonrpc": "2.0", "error": f}
		if len(id) > 0 {
			m["id"] = id
		}
		write(w, status, m)
	}
	if !isJSON(q) {
		plainFail(w, http.StatusUnsupportedMediaType, "send application/json")
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, q.Body, maxBody))
	if err != nil {
		plainFail(w, http.StatusRequestEntityTooLarge, "at most 64 KB")
		return
	}
	var r request
	if !json.Valid(b) {
		fail(400, nil, fault{Code: -32700, Message: "Parse error"})
		return
	}
	if json.Unmarshal(b, &r) != nil || r.JSONRPC != "2.0" || r.Method == "" {
		fail(400, nil, fault{Code: -32600, Message: "Invalid request"})
		return
	}
	if len(r.ID) == 0 || string(r.ID) == "null" {
		w.WriteHeader(http.StatusAccepted) // a notification
		return
	}
	var p struct {
		Meta      map[string]json.RawMessage `json:"_meta"`
		Version   string                     `json:"protocolVersion"`
		Name      string                     `json:"name"`
		Arguments json.RawMessage            `json:"arguments"`
	}
	if len(r.Params) > 0 && json.Unmarshal(r.Params, &p) != nil {
		fail(400, r.ID, fault{Code: -32602, Message: "Invalid params"})
		return
	}
	head := q.Header.Get("MCP-Protocol-Version")
	var said string
	_ = json.Unmarshal(p.Meta[metaVer], &said)
	isOld := r.Method == "initialize" || said == "" && (head == "" || slices.Contains(old, head))
	if !isOld {
		if f := checkModern(q, r.Method, p.Name, head, said, p.Meta[metaCap]); f != nil {
			fail(400, r.ID, *f)
			return
		}
	}
	answer := func(m map[string]any) {
		if !isOld {
			m["resultType"] = "complete"
		}
		write(w, 200, map[string]any{"jsonrpc": "2.0", "id": r.ID, "result": m})
	}
	info := map[string]any{"name": "vnvr", "title": "VNVR", "version": s.Version}
	can := map[string]any{"tools": map[string]any{}}
	switch r.Method {
	case "initialize":
		v := old[0]
		if slices.Contains(old, p.Version) {
			v = p.Version
		}
		answer(map[string]any{"protocolVersion": v, "capabilities": can, "serverInfo": info, "instructions": s.Instructions})
	case "server/discover":
		answer(map[string]any{"supportedVersions": append([]string{modern}, old...), "capabilities": can, "_meta": map[string]any{"io.modelcontextprotocol/serverInfo": info}, "instructions": s.Instructions, "ttlMs": 0, "cacheScope": "private"})
	case "ping":
		answer(map[string]any{})
	case "tools/list":
		l := []map[string]any{}
		for _, t := range who.Tools() {
			l = append(l, describe(t))
		}
		m := map[string]any{"tools": l}
		if !isOld { // a key can be changed at any time
			m["ttlMs"], m["cacheScope"] = 0, "private"
		}
		answer(m)
	case "tools/call":
		out, err := call(q.Context(), who, p.Name, p.Arguments)
		if errors.Is(err, ErrNoTool) {
			fail(200, r.ID, fault{Code: -32602, Message: "Unknown tool: " + p.Name})
			return
		}
		if err != nil {
			answer(map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": words(err)}}})
			return
		}
		if len(out.Picture) > 0 {
			answer(map[string]any{"content": []any{map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(out.Picture), "mimeType": out.Mime}}})
			return
		}
		text, err := json.Marshal(out.Data)
		if err != nil {
			fail(500, r.ID, fault{Code: -32603, Message: "Internal error"})
			return
		}
		answer(map[string]any{"content": []any{map[string]any{"type": "text", "text": string(text)}}, "structuredContent": json.RawMessage(text)})
	default:
		status := 404
		if isOld {
			status = 200
		}
		fail(status, r.ID, fault{Code: -32601, Message: "Method not found"})
	}
}

// checkModern applies what 2026-07-28 asks of every request.
func checkModern(q *http.Request, method, name, head, said string, can json.RawMessage) *fault {
	mismatch := func(what string) *fault { return &fault{Code: -32020, Message: "Header mismatch: " + what} }
	switch {
	case head == "" || said != "" && head != said:
		return mismatch("MCP-Protocol-Version")
	case head != modern:
		return &fault{Code: -32022, Message: "Unsupported protocol version", Data: map[string]any{"supported": append([]string{modern}, old...), "requested": head}}
	case said == "" || !strings.HasPrefix(strings.TrimSpace(string(can)), "{"):
		return &fault{Code: -32602, Message: "Invalid params: _meta needs the protocol version and the client capabilities"}
	case header(q, "Mcp-Method") != method:
		return mismatch("Mcp-Method")
	case method == "tools/call" && header(q, "Mcp-Name") != name:
		return mismatch("Mcp-Name")
	}
	return nil
}

// header reads a value that may be wrapped as =?base64?...?=.
func header(q *http.Request, k string) string {
	v := q.Header.Get(k)
	if in, ok := strings.CutPrefix(v, "=?base64?"); ok {
		if b, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(in, "?=")); err == nil {
			return string(b)
		}
	}
	return v
}

func describe(t Tool) map[string]any {
	args := t.Args
	if args == nil {
		args = map[string]Arg{}
	}
	in := map[string]any{"type": "object", "properties": args, "additionalProperties": false}
	if len(t.Required) > 0 {
		in["required"] = t.Required
	}
	return map[string]any{"name": t.Name, "title": t.Title, "description": t.Description, "inputSchema": in,
		"annotations": map[string]any{"title": t.Title, "readOnlyHint": !t.Changes, "destructiveHint": t.Changes, "openWorldHint": t.Changes}}
}

// words are what a caller may know of err.
func words(err error) string {
	var p Problem
	switch {
	case errors.As(err, &p):
		return string(p)
	case errors.Is(err, ErrBusy):
		return "Too many requests. Wait a minute."
	}
	return "VNVR could not do this."
}

// call checks the arguments against the tool and runs it.
func call(ctx context.Context, who Caller, name string, raw json.RawMessage) (Out, error) {
	l := who.Tools()
	i := slices.IndexFunc(l, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return Out{}, ErrNoTool
	}
	args := map[string]any{}
	if len(raw) > 0 && string(raw) != "null" && json.Unmarshal(raw, &args) != nil {
		return Out{}, Problem("The arguments must be a JSON object.")
	}
	for _, k := range l[i].Required {
		if _, ok := args[k]; !ok {
			return Out{}, Problem("Missing: " + k)
		}
	}
	for k, v := range args {
		a, ok := l[i].Args[k]
		if !ok {
			return Out{}, Problem("Unknown argument: " + k)
		}
		if !a.takes(v) {
			return Out{}, Problem("Wrong value for " + k + ": " + a.Description)
		}
	}
	b, err := json.Marshal(args)
	if err != nil {
		return Out{}, err
	}
	return who.Call(ctx, name, b)
}

func (a Arg) takes(v any) bool {
	switch v := v.(type) {
	case string:
		return a.Type == "string" && len(v) <= 1000 && (len(a.Enum) == 0 || slices.Contains(a.Enum, v))
	case bool:
		return a.Type == "boolean"
	case float64:
		return (a.Type == "number" || a.Type == "integer" && v == float64(int64(v))) && (a.Minimum == nil || v >= *a.Minimum) && (a.Maximum == nil || v <= *a.Maximum)
	}
	return false
}

// ---- plain HTTP ----

// api runs the same tools for programs that do not speak MCP: arguments in
// the address (GET, only for what changes nothing) or as a JSON object (POST).
func (s *Server) api(w http.ResponseWriter, q *http.Request, who Caller, name string) {
	l := who.Tools()
	i := slices.IndexFunc(l, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		plainFail(w, http.StatusNotFound, "not found")
		return
	}
	var raw json.RawMessage
	switch {
	case q.Method == http.MethodGet && !l[i].Changes:
		raw = fromQuery(l[i], q.URL.Query())
	case q.Method == http.MethodPost && isJSON(q):
		b, err := io.ReadAll(http.MaxBytesReader(w, q.Body, maxBody))
		if err != nil {
			plainFail(w, http.StatusRequestEntityTooLarge, "at most 64 KB")
			return
		}
		raw = b
	case q.Method == http.MethodPost:
		plainFail(w, http.StatusUnsupportedMediaType, "send application/json")
		return
	default:
		w.Header().Set("Allow", "POST")
		plainFail(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	out, err := call(q.Context(), who, name, raw)
	switch p := Problem(""); {
	case errors.Is(err, ErrBusy):
		plainFail(w, http.StatusTooManyRequests, words(err))
	case errors.As(err, &p):
		plainFail(w, http.StatusUnprocessableEntity, words(err))
	case err != nil:
		plainFail(w, http.StatusBadGateway, words(err))
	case len(out.Picture) > 0:
		w.Header().Set("Content-Type", out.Mime)
		_, _ = w.Write(out.Picture)
	default:
		write(w, 200, out.Data)
	}
}

func fromQuery(t Tool, v url.Values) json.RawMessage {
	m := map[string]any{}
	for k := range v {
		s := v.Get(k)
		m[k] = s
		switch t.Args[k].Type {
		case "integer", "number":
			if n, err := strconv.ParseFloat(s, 64); err == nil {
				m[k] = n
			}
		case "boolean":
			if b, err := strconv.ParseBool(s); err == nil {
				m[k] = b
			}
		}
	}
	b, err := json.Marshal(m)
	if err != nil { // a number JSON has no word for
		return json.RawMessage(`[]`)
	}
	return b
}
