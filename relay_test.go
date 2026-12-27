package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

type fake struct{ switched bool }

func (f *fake) apps() ([]application, error) {
	return []application{{ID: "codex", Label: "Codex", Count: 2}, {ID: "claude", Label: "Claude Code", Count: 3}}, nil
}
func (f *fake) list(app string) ([]card, error) {
	if app == "claude" {
		return []card{{ID: "x", Label: "DeepSeek", Badges: []string{"协议不同"}, Quota: "每周已用 92%", Current: true, Five: -1, Week: -1}, {ID: "y", Label: "OpenCode Go", CanDirect: true, Quota: "5 小时剩余 100% 宽裕 每周 65% · 每月 80% 7h20m后重置", Action: "开启路由", Hint: "需要路由", Five: -1, Week: -1}, {ID: "z", Label: "Command Code", Quota: "每月已用完", Five: -1, Week: -1}}, nil
	}
	return []card{
		{ID: "a", Official: true, Label: "OpenAI Official", Current: !f.switched, Plan: "Plus", Five: 59, Week: 70, FiveReset: "4h07m后重置", WeekReset: "6d10h后重置"},
		{ID: "b", Action: "切换", Official: true, Label: "OpenAI Official (chris@example.com)", Current: f.switched, Plan: "Plus", Five: 100, Week: 69, WeekReset: "6d09h后重置"},
	}, nil
}
func (f *fake) change(app, id, from, op string) ([]card, error) {
	if app == "claude" && id == "y" && from == "x" && (op == "开启路由" || op == "仍然直连切换") {
		cards, _ := f.list(app)
		cards[0].Current = false
		cards[1].Current = true
		cards[1].Status = map[string]string{"开启路由": "路由中", "仍然直连切换": "使用中"}[op]
		return cards, nil
	}
	if app != "codex" || op != "切换" || f.switched || from != "a" || id != "b" {
		return nil, unsafeState
	}
	f.switched = true
	return f.list(app)
}
func TestLocalHost(t *testing.T) {
	endpoint := os.Getenv("CC_TEST_SOCKET")
	if !strings.HasPrefix(endpoint, "ws://127.0.0.1:") {
		t.Skip("local integration only")
	}
	d, e := openStore(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	s := service{d, os.Getenv("CC_TEST_KEY"), new(fake)}
	token, e := s.issue()
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	t.Fatal(connect(ctx, endpoint, s, func() { fmt.Println("INVITE", token) }))
}
func TestProtocol(t *testing.T) {
	d, e := openStore(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	f := new(fake)
	s := service{d, "test", f}
	invite, e := s.issue()
	if e != nil {
		t.Fatal(e)
	}
	call := func(tok string, a action) (packet, reply) {
		raw := strings.Split(tok, ".")[0]
		key, _ := b64.DecodeString(raw)
		g, _ := aead(key)
		msg, _ := json.Marshal(a)
		p := packet{Kid: hash(raw)}
		p.Box = b64.EncodeToString(g.Seal(nil, nil, msg, []byte("request:"+p.Kid)))
		res := s.handle(p)
		var r reply
		if res.Box != "" {
			ct, _ := b64.DecodeString(res.Box)
			plain, e := g.Open(nil, nil, ct, []byte("response:"+p.Box))
			if e != nil || json.Unmarshal(plain, &r) != nil {
				t.Fatal("invalid reply")
			}
		}
		return p, r
	}
	now := time.Now().Unix()
	p, pair := call(invite, action{Op: "pair", At: now})
	if pair.Key == "" || s.handle(p).Box != "" {
		t.Fatal("invite reuse")
	}
	p, cards := call(pair.Key, action{Op: "cards", At: now})
	if len(cards.Cards) != 2 || s.handle(p).Box != "" {
		t.Fatal("replay")
	}
	call(pair.Key, action{Op: "switch", At: now - 500, ID: "b", From: "a"})
	if f.switched {
		t.Fatal("expired change")
	}
	call(pair.Key, action{Op: "logout", At: now})
	call(pair.Key, action{Op: "switch", At: now, ID: "b", From: "a"})
	if f.switched {
		t.Fatal("revoked device")
	}
}
