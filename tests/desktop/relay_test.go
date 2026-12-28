package desktop_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"cc-remote/internal/remote"
)

func TestLocalHost(t *testing.T) {
	endpoint := os.Getenv("CC_TEST_SOCKET")
	if !strings.HasPrefix(endpoint, "ws://127.0.0.1:") {
		t.Skip("local integration only")
	}
	d, e := remote.OpenStore(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	s := remote.NewService(d, os.Getenv("CC_TEST_KEY"), new(fake))
	token, e := s.Issue()
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	t.Fatal(remote.Connect(ctx, endpoint, s, func() { fmt.Println("INVITE", token) }))
}

func TestProtocol(t *testing.T) {
	d, e := remote.OpenStore(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	f := new(fake)
	s := remote.NewService(d, "test", f)
	invite, e := s.Issue()
	if e != nil {
		t.Fatal(e)
	}
	call := func(tok string, a remote.Request) (remote.Packet, remote.Reply) {
		raw := strings.Split(tok, ".")[0]
		key, _ := base64.RawURLEncoding.DecodeString(raw)
		block, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		g, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			t.Fatal(err)
		}
		msg, _ := json.Marshal(a)
		p := remote.Packet{Kid: fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))}
		p.Box = base64.RawURLEncoding.EncodeToString(g.Seal(nil, nil, msg, []byte("request:"+p.Kid)))
		res := s.Handle(p)
		var r remote.Reply
		if res.Box != "" {
			ct, _ := base64.RawURLEncoding.DecodeString(res.Box)
			plain, e := g.Open(nil, nil, ct, []byte("response:"+p.Box))
			if e != nil || json.Unmarshal(plain, &r) != nil {
				t.Fatal("invalid reply")
			}
		}
		return p, r
	}
	now := time.Now().Unix()
	p, pair := call(invite, remote.Request{Op: "pair", At: now})
	if pair.Key == "" || s.Handle(p).Box != "" {
		t.Fatal("invite reuse")
	}
	p, cards := call(pair.Key, remote.Request{Op: "cards", At: now})
	if cards.Expires <= now || len(cards.Cards) != 2 || s.Handle(p).Box != "" {
		t.Fatal("replay")
	}
	call(pair.Key, remote.Request{Op: "switch", App: "codex", Action: "切换", At: now - 500, ID: "b", From: "a"})
	if f.switched {
		t.Fatal("expired change")
	}
	f.empty = true
	_, empty := call(pair.Key, remote.Request{Op: "switch", App: "codex", Action: "切换", At: now, ID: "b", From: "a"})
	if empty.Error == "" || f.switched {
		t.Fatal("switch without an enabled app")
	}
	f.empty = false
	_, result := call(pair.Key, remote.Request{Op: "switch", App: "codex", Action: "切换", At: now, ID: "b", From: "a"})
	if !f.switched || len(result.Cards) != 2 || !result.Cards[1].Current {
		t.Fatal("valid change rejected")
	}
	f.switched = false
	call(pair.Key, remote.Request{Op: "logout", At: now})
	call(pair.Key, remote.Request{Op: "switch", App: "codex", Action: "切换", At: now, ID: "b", From: "a"})
	if f.switched {
		t.Fatal("revoked device")
	}
}
