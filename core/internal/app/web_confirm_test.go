package app_test

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/speech"
)

// webClient is a connection of the web interface whose password was not typed
// again; asked collects the methods that wanted it.
func (e *env) webClient(asked *[]string) *rpc.Client {
	e.t.Helper()
	ours, theirs := net.Pipe()
	go e.srv.ServeWeb(theirs, rpc.WebOptions{
		Actor: rpc.Actor{Kind: rpc.ActorWeb, ID: "192.168.1.2"},
		Guard: func(string, json.RawMessage) error { return nil },
		Confirm: func(method string) error {
			*asked = append(*asked, method)
			return rpc.NewError(rpc.CodeConfirm, "Type the administrator password to continue")
		},
	})
	c := rpc.NewClient(ours, nil)
	e.t.Cleanup(func() { c.Close() })
	if err := c.Call(context.Background(), rpc.MethodHello, rpc.HelloParams{Proto: 1}, &rpc.HelloResult{}); err != nil {
		e.t.Fatal(err)
	}
	return c
}

// A browser left signed in must not be able to point a device, and with it the
// stored password, at another address, or alerts at another chat.
func TestWebAsksBeforeSecretsMove(t *testing.T) {
	api := fakes.NewTelegramAPI(botToken, "111")
	defer api.Close()
	e := newEnv(t, func(d *app.Deps) { d.TelegramAPI = api.URL() })
	local := e.connect()
	d := e.addHik(local)
	var asked []string
	web := e.webClient(&asked)

	var res rpc.DeviceResult
	err := call(web, app.MethodDevicesUpdate, app.DevicesUpdateParams{DeviceID: d.ID, Host: ptrS("192.168.1.200")}, &res)
	wantCode(t, err, rpc.CodeConfirm)
	err = call(web, app.MethodDevicesUpdate, app.DevicesUpdateParams{DeviceID: d.ID, Host: ptrS("192.168.1.200"), Username: ptrS("other")}, &res)
	wantCode(t, err, rpc.CodeConfirm)
	// A rename sends nothing anywhere.
	if err := call(web, app.MethodDevicesUpdate, app.DevicesUpdateParams{DeviceID: d.ID, Name: ptrS("Gate")}, &res); err != nil {
		t.Fatal(err)
	}

	tok := botToken
	bot := rpc.NotifyIdentitySetParams{Provider: "telegram", Token: &tok}
	wantCode(t, call(web, rpc.MethodNotifyIdentitySet, bot, nil), rpc.CodeConfirm)
	bot.ID, bot.Token = addBot(t, local, "telegram", botToken, false), nil
	bot.Chats = []rpc.NotifyChat{{ID: "111"}}
	wantCode(t, call(web, rpc.MethodNotifyIdentitySet, bot, nil), rpc.CodeConfirm)
	if err := call(local, rpc.MethodNotifyIdentitySet, bot, nil); err != nil {
		t.Fatal(err)
	}
	if err := call(web, rpc.MethodNotifyIdentitySet, bot, nil); err != nil {
		t.Fatal("saving the same chats", err)
	}
	address := "https://hooks.example.com/x"
	hook := rpc.NotifyConfigSetParams{Webhook: &rpc.WebhookConfigSet{URL: &address}}
	wantCode(t, call(web, rpc.MethodNotifyConfigSet, hook, nil), rpc.CodeConfirm)

	want := []string{"devices.update", "devices.update", "notify.identity.set", "notify.identity.set", "notify.config.set"}
	if len(asked) != len(want) {
		t.Fatal(asked)
	}
}

// The keys of other systems in a scenario are not shown to a browser left
// signed in, and saving there keeps them.
func TestWebDoesNotShowScenarioKeys(t *testing.T) {
	e := newEnv(t)
	defer e.app.StartFlows(context.Background(), &speech.Speaker{OS: "none"})()
	local := e.connect()
	d := e.addHik(local)
	f := flows.Flow{Name: "A", Icon: "workflow", Nodes: []flows.Node{
		{ID: "s", Type: flows.Start, Cfg: flows.Cfg{Cams: []flows.Cam{{Device: d.ID, Channel: 1}}}},
		{ID: "t", Type: flows.Clock, Cfg: flows.Cfg{Every: 60}},
		{ID: "a", Type: flows.API, Cfg: flows.Cfg{Method: "GET", URL: "https://api.example.com/", Auth: "bearer", Secret: "topsecret-1",
			Headers: []flows.Pair{{Name: "X-Api-Key", Value: "topsecret-2"}, {Name: "Accept", Value: "text/plain"}}, Query: []flows.Pair{{Name: "token", Value: "topsecret-3"}}}},
	}, Edges: []flows.Edge{{ID: "1", From: "s", Port: "out", To: "t"}, {ID: "2", From: "t", Port: "yes", To: "a"}}}
	var saved rpc.FlowState
	if err := call(local, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f}, &saved); err != nil {
		t.Fatal(err)
	}
	var asked []string
	web := e.webClient(&asked)
	get := func(c *rpc.Client) (flows.Flow, string) {
		var l rpc.FlowsListResult
		if err := call(c, rpc.MethodFlowsList, nil, &l); err != nil || len(l.Flows) != 1 {
			t.Fatal(l, err)
		}
		b, _ := json.Marshal(l)
		return l.Flows[0].Flow, string(b)
	}
	seen, text := get(web)
	if strings.Contains(text, "topsecret") || !strings.Contains(text, "text/plain") {
		t.Fatal(text)
	}
	seen.Name = "B"
	var back json.RawMessage
	if err := call(web, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: seen}, &back); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(back), "topsecret") {
		t.Error("saving gave the keys back")
	}
	if _, text = get(local); strings.Count(text, "topsecret-") != 3 || !strings.Contains(text, `"B"`) {
		t.Error("the keys were not kept", text)
	}
	// Under a name that is shown, a stand-in is refused.
	moved, _ := get(web)
	for i := range moved.Nodes {
		if moved.Nodes[i].ID == "a" {
			moved.Nodes[i].Cfg.Headers[0].Name = "Accept-Language"
		}
	}
	if call(web, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: moved}, nil) == nil {
		t.Error("a key moved to where it is shown")
	}
	if len(asked) != 0 {
		t.Error("saving a scenario that is off asked for the password", asked)
	}
	// Having it sent somewhere needs the password.
	c := seen.Nodes[2].Cfg
	c.URL = "https://elsewhere.example.com/"
	wantCode(t, call(web, rpc.MethodFlowsSend, rpc.FlowsSendParams{Cfg: c, Accept: true}, nil), rpc.CodeConfirm)
}
