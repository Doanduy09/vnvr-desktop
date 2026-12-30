package flows

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAPIAndCond(t *testing.T) {
	f := flow(t, Cfg{}, "s.out>p p.yes>h h.yes>c h.no>x c.yes>y c.no>z", n("p", Plate, Cfg{}),
		n("h", API, Cfg{Method: "POST", URL: "https://a.vn/x/{camera}?k=1", Query: []Pair{{"plate", "{plate}"}}, Headers: []Pair{{"X-Key", "s"}},
			Body: BodyJSON, Raw: `{"p": "{plate}", "n": 1}`, Pick: "data.0.left"}),
		n("c", Cond, Cfg{Left: "reply", Op: OpMore, Value: "2,5"}),
		n("x", Mark, Cfg{Label: "failed"}), n("y", Speak, Cfg{Text: "{reply} {status}"}), n("z", Mark, Cfg{Label: "few"}))
	const sent = `POST https://a.vn/x/Gate?k=1&plate=5%221%26A s {"p": "5\"1\u0026A", "n": 1} `
	for _, c := range []struct {
		status      int
		reply, want string
	}{
		{200, `{"data":[{"left":3}]}`, sent + "speak:computer:3 200"},
		{201, `{"data":[{"left":2}]}`, sent + "mark:few"},
		{200, `{"data":[]}`, sent + "mark:few"},
		{404, `no`, sent + "mark:failed"},
	} {
		d := &fake{status: c.status, reply: c.reply}
		run(t, f, d, func(e *Engine, runs func() []Run) {
			e.Observe(Event{Type: Plate, Cam: cam, At: time.Now(), Plate: `5"1&A`, Picture: []byte("x")})
			r := runs()
			if got := strings.Join(d.list(), " "); got != c.want {
				t.Errorf("%d: %s", c.status, got)
			}
			if s := r[0].Steps[1]; (s.Error != "") != (c.status == 404) || s.Data["status"] == "" || !strings.HasPrefix(s.Note, "HTTP ") {
				t.Errorf("%+v", s)
			}
		})
	}
}

func TestRequestBodies(t *testing.T) {
	v := map[string]string{"person": "A&B\r\nX: 1"}
	c := Cfg{Method: "PUT", URL: "http://h/", Auth: AuthBasic, User: "u", Secret: "p", Body: BodyForm, Fields: []Pair{{"who", "{person}"}}, Headers: []Pair{{"X-Who", "{person}"}}}
	q, err := c.request(v, nil)
	if err != nil || string(q.Body) != "who=A%26B%0D%0AX%3A+1" || q.Header.Get("Authorization") != "Basic dTpw" || strings.ContainsAny(q.Header.Get("X-Who"), "\r\n") {
		t.Errorf("%+v %q %v", q, q.Body, err)
	}
	c.Body, c.Picture = BodyMulti, true
	if q, _ = c.request(v, []byte("JPG")); !strings.Contains(string(q.Body), "JPG") || !strings.HasPrefix(q.Header.Get("Content-Type"), "multipart/form-data") {
		t.Errorf("%q", q.Body)
	}
	c.Body, c.Raw = BodyJSON, `{"i": "{picture}"}`
	if q, _ = c.request(v, []byte("JPG")); string(q.Body) != `{"i": "SlBH"}` {
		t.Errorf("%q", q.Body)
	}
	c.Method = "GET"
	if q, _ = c.request(v, nil); q.Body != nil {
		t.Errorf("%q", q.Body)
	}
}

func TestCondHolds(t *testing.T) {
	for _, c := range []struct {
		left, op, value, v string
		want               bool
	}{{"plate", OpIs, "51f 12345", "51F-123.45", true}, {"answer", OpHas, "CỔNG", "ở cổng", true}, {"answer", OpHasNot, "x", "", true},
		{"reply", OpLess, "3", "abc", false}, {"reply", OpEmpty, "", " ", true}, {"person", OpFilled, "", "An", true}, {"status", OpNot, "200", "200", false}} {
		if got := (&Cfg{Left: c.left, Op: c.op, Value: c.value}).holds(c.v); got != c.want {
			t.Errorf("%+v = %v", c, got)
		}
	}
}

func TestClockAt(t *testing.T) {
	day := func(h, m, s int) time.Time { return time.Date(2026, 12, 30, h, m, s, 0, time.Local) } // a Wednesday
	for _, c := range []struct {
		days      []int
		last, now time.Time
		want      bool
	}{{nil, day(6, 59, 59), day(7, 0, 0), true}, {nil, day(7, 0, 0), day(7, 0, 1), false}, {[]int{3}, day(6, 59, 59), day(7, 0, 0), true},
		{[]int{4}, day(6, 59, 59), day(7, 0, 0), false}, {nil, day(5, 0, 0), day(9, 0, 0), false}} {
		if got := (&Cfg{At: "07:00", Days: c.days}).due(c.last, c.now); got != c.want {
			t.Errorf("%+v = %v", c, got)
		}
	}
}

// Any number goes; only what cannot be one is refused.
func TestFreeNumbers(t *testing.T) {
	for _, c := range []struct {
		typ string
		cfg Cfg
		ok  bool
	}{{Clock, Cfg{Every: 7}, true}, {Clock, Cfg{}, false}, {Clock, Cfg{At: "25:00"}, false}, {Once, Cfg{Gap: 1}, true}, {Wait, Cfg{Secs: 100000}, true},
		{Wait, Cfg{Secs: -1}, false}, {Ask, Cfg{Limit: 900, Retry: 12}, true}, {Face, Cfg{Wait: 600}, true}, {API, Cfg{Method: "TRACE"}, false},
		{API, Cfg{Headers: []Pair{{"a b", "x"}}}, false}, {Cond, Cfg{Left: "x", Op: OpIs}, false}} {
		if err := c.cfg.check(c.typ); (err == nil) != c.ok || err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s %+v: %v", c.typ, c.cfg, err)
		}
	}
	f := Flow{Nodes: []Node{n("w", Wait, Cfg{Secs: 7200}), n("a", Ask, Cfg{Limit: 900, Retry: 2})}}
	if got := f.timeout(); got < runTimeout+2*time.Hour+45*time.Minute {
		t.Error(got)
	}
	f.Nodes = append(f.Nodes, n("b", Ask, Cfg{Limit: maxSecs, Retry: maxRetry}))
	if f.timeout() <= 0 {
		t.Error("overflow")
	}
	a := Flow{ID: "f", Name: "x", Nodes: []Node{n("s", Start, Cfg{}), n("h", API, Cfg{Method: "POST", URL: "http://h", Body: BodyJSON, Raw: "{"})}, Edges: wires("s.out>h")}
	if err := a.Normalize(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range a.Problems() {
		found = found || p.Code == BadJSON
	}
	if !found {
		t.Error("JSON not checked")
	}
}

// Any value of an answer can be used further on, also of one that says no.
func TestAnswerValues(t *testing.T) {
	const no = `{"success":false,"error":{"code":"E42","message":"Wrong \"plate\""},"a.b":7,"list":[{"n":1}]}`
	f := flow(t, Cfg{}, "s.out>p p.yes>h h.no>c c.yes>m", n("p", Plate, Cfg{}),
		n("h", API, Cfg{Method: "POST", URL: "https://a.vn/"}), n("c", Cond, Cfg{Left: "reply", Pick: "error.code", Op: OpIs, Value: "e42"}),
		n("m", Speak, Cfg{Text: "{status}: {reply.error.message} {reply.a.b} {reply.list.0.n} {reply.none}|"}))
	d := &fake{status: 422, reply: no}
	run(t, f, d, func(e *Engine, runs func() []Run) {
		e.Observe(Event{Type: Plate, Cam: cam, At: time.Now(), Plate: "1"})
		s := runs()[0].Steps
		if got := strings.Join(d.list(), " "); !strings.HasSuffix(got, `speak:computer:422: Wrong "plate" 7 1 |`) {
			t.Error(got)
		}
		if s[1].Data["body"] != no || s[2].Data["body"] != "" || s[1].Error == "" {
			t.Errorf("%+v", s)
		}
	})
	v := map[string]string{"plate": `51"F`, "status": "200", "reply": `{"n":1.50,"s":"a\"b","l":[1,{"x":true}]}`}
	c := Cfg{Method: "POST", URL: "http://h/", Body: BodyJSON}
	for raw, want := range map[string]string{
		`{"a":"\"{plate}","b":{plate},"c":{status},"d":{person}}`:      `{"a":"\"51\"F","b":"51\"F","c":200,"d":null}`,
		`{"a":{reply.n},"b":"{reply.n}","c":{reply.l},"d":{reply.zz}}`: `{"a":1.50,"b":"1.50","c":[1,{"x":true}],"d":null}`,
		`{"a":{reply},"b":{reply.s},"c":"{reply.s}"}`:                  `{"a":{"n":1.50,"s":"a\"b","l":[1,{"x":true}]},"b":"a\"b","c":"a\"b"}`,
	} {
		c.Raw = raw
		if q, err := c.Fill(v, nil); c.badJSON() || err != nil || string(q.Body) != want {
			t.Errorf("%s: %s, %v", raw, q.Body, err)
		}
	}
}
