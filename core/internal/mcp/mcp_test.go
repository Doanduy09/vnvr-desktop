package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fake struct{}

func (fake) Tools() []Tool {
	max := 5.0
	return []Tool{{Name: "look", Description: "d", Args: map[string]Arg{"n": {Type: "integer", Maximum: &max}, "all": {Type: "boolean"}}},
		{Name: "do", Changes: true, Args: map[string]Arg{"what": {Type: "string"}}, Required: []string{"what"}}, {Name: "pic"}, {Name: "broken"}}
}

func (fake) Call(_ context.Context, t string, args json.RawMessage) (Out, error) {
	switch t {
	case "pic":
		return Out{Picture: []byte("jpg"), Mime: "image/jpeg"}, nil
	case "broken":
		return Out{}, errors.New("password=secret")
	}
	return Out{Data: map[string]any{"did": t, "args": args}}, nil
}

func TestServer(t *testing.T) {
	s := httptest.NewServer(&Server{Version: "1", Who: func(k, _ string) (Caller, error) {
		if k == "busy" {
			return nil, ErrBusy
		}
		if k != "k" {
			return nil, ErrKey
		}
		return fake{}, nil
	}})
	defer s.Close()
	const meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	now := func(method, name string) map[string]string {
		h := map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": method}
		if name != "" {
			h["Mcp-Name"] = name
		}
		return h
	}
	for _, x := range []struct {
		name, method, path, body string
		head                     map[string]string
		code                     int
		want                     string
	}{
		{"no key", "POST", "/mcp", `{}`, map[string]string{"Authorization": ""}, 401, "valid key"},
		{"wrong key", "POST", "/mcp", `{}`, map[string]string{"Authorization": "Bearer x"}, 401, ""},
		{"key in the address", "GET", "/api/v1/look?key=k", "", map[string]string{"Authorization": ""}, 401, ""},
		{"too many", "POST", "/mcp", `{}`, map[string]string{"Authorization": "Bearer busy"}, 429, ""},
		{"a web page", "POST", "/mcp", `{}`, map[string]string{"Origin": "http://evil.example"}, 403, ""},
		{"stream", "GET", "/mcp", "", nil, 405, ""},
		{"elsewhere", "GET", "/", "", nil, 404, ""},
		{"not JSON", "POST", "/mcp", `{`, nil, 400, "-32700"},
		{"batch", "POST", "/mcp", `[]`, nil, 400, "-32600"},
		{"form", "POST", "/mcp", `{}`, map[string]string{"Content-Type": "text/plain"}, 415, ""},
		{"too big", "POST", "/mcp", strings.Repeat("x", 70<<10), nil, 413, ""},
		// With a handshake.
		{"initialize", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, nil, 200, `"protocolVersion":"2025-06-18"`},
		{"initialize, unknown", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999"}}`, nil, 200, `"protocolVersion":"2025-11-25"`},
		{"notification", "POST", "/mcp", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil, 202, ""},
		{"list", "POST", "/mcp", `{"jsonrpc":"2.0","id":"a","method":"tools/list"}`, nil, 200, `"readOnlyHint":true`},
		{"call", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"look","arguments":{"n":2}}}`, map[string]string{"MCP-Protocol-Version": "2025-06-18"}, 200, `"structuredContent":{"args":{"n":2},"did":"look"}`},
		{"unknown tool", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"zz"}}`, nil, 200, `-32602`},
		{"unknown argument", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"look","arguments":{"x":2}}}`, nil, 200, `"isError":true`},
		{"too large a number", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"look","arguments":{"n":6}}}`, nil, 200, `"isError":true`},
		{"picture", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pic"}}`, nil, 200, `"data":"anBn"`},
		{"inner words stay", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"broken"}}`, nil, 200, `VNVR could not do this.`},
		// Without.
		{"discover", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + meta + `}}`, now("server/discover", ""), 200, `"supportedVersions":["2026-07-28"`},
		{"list now", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + meta + `}}`, now("tools/list", ""), 200, `"resultType":"complete"`},
		{"call now", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"do","arguments":{"what":"x"},` + meta + `}}`, now("tools/call", "=?base64?ZG8=?="), 200, `"did":"do"`},
		{"other name in the header", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"do","arguments":{"what":"x"},` + meta + `}}`, now("tools/call", "look"), 400, `-32020`},
		{"no meta", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, now("tools/list", ""), 400, `-32602`},
		{"later version", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{"MCP-Protocol-Version": "2030-01-01"}, 400, `-32022`},
		{"no such method", "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"x","params":{` + meta + `}}`, now("x", ""), 404, `-32601`},
		// Plain.
		{"get", "GET", "/api/v1/look?n=3&all=true", "", nil, 200, `{"args":{"all":true,"n":3},"did":"look"}`},
		{"get, wrong type", "GET", "/api/v1/look?n=NaN", "", nil, 422, ""},
		{"get does nothing", "GET", "/api/v1/do?what=x", "", nil, 405, ""},
		{"post", "POST", "/api/v1/do", `{"what":"x"}`, nil, 200, `"did":"do"`},
		{"post, missing", "POST", "/api/v1/do", `{}`, nil, 422, "Missing: what"},
		{"post a form", "POST", "/api/v1/do", `what=x`, map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, 415, ""},
		{"picture", "GET", "/api/v1/pic", "", map[string]string{"Authorization": "Basic eDpr"}, 200, "jpg"},
		{"inner words stay", "GET", "/api/v1/broken", "", nil, 502, "could not"},
		{"no such tool", "GET", "/api/v1/zz", "", nil, 404, ""},
	} {
		q, _ := http.NewRequest(x.method, s.URL+x.path, strings.NewReader(x.body))
		q.Header.Set("Authorization", "Bearer k")
		q.Header.Set("Content-Type", "application/json")
		for k, v := range x.head {
			q.Header.Set(k, v)
		}
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != x.code || !strings.Contains(string(b), x.want) || strings.Contains(string(b), "secret") {
			t.Errorf("%s: %d %s", x.name, r.StatusCode, b)
		}
	}
}
