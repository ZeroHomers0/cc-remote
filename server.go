package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"time"
	"unsafe"
)

func hash(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func protect(data []byte, seal bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty key")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
func openStore(path string) (*sql.DB, error) {
	d, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	d.SetMaxOpenConns(1)
	_, e = d.Exec(`PRAGMA busy_timeout=3000;
 CREATE TABLE IF NOT EXISTS keys(kid TEXT PRIMARY KEY,secret BLOB,expires INTEGER,kind TEXT);
 CREATE TABLE IF NOT EXISTS seen(nonce TEXT PRIMARY KEY,expires INTEGER);
 CREATE TABLE IF NOT EXISTS audit(at INTEGER,action TEXT,ok INTEGER);`)
	return d, e
}

type controller interface {
	apps() ([]application, error)
	list(string) ([]card, error)
	change(string, string, string, string) ([]card, error)
}
type service struct {
	d      *sql.DB
	secret string
	b      controller
}

var b64 = base64.RawURLEncoding

type packet struct {
	ID  string `json:"id"`
	Kid string `json:"kid,omitempty"`
	Box string `json:"box"`
}
type action struct {
	Op, ID, From, App, Action string
	At                        int64
}
type reply struct {
	Key, Error string
	Cards      []card
	Apps       []application
	App        string
}

func (s service) newKey(tx *sql.Tx, kind string, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, e := rand.Read(raw); e != nil {
		return "", e
	}
	enc, e := protect(raw, true)
	if e != nil {
		return "", e
	}
	key := b64.EncodeToString(raw)
	kid := hash(key)
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write([]byte(kid))
	_, e = tx.Exec("INSERT INTO keys VALUES(?,?,?,?)", kid, enc, time.Now().Add(ttl).Unix(), kind)
	return key + "." + hex.EncodeToString(mac.Sum(nil)), e
}
func (s service) issue() (string, error) {
	tx, e := s.d.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM keys WHERE kind='pair' OR expires<=unixepoch()"); e != nil {
		return "", e
	}
	key, e := s.newKey(tx, "pair", 5*time.Minute)
	if e != nil {
		return "", e
	}
	return key, tx.Commit()
}
func aead(key []byte) (cipher.AEAD, error) {
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Bind responses to the exact encrypted request. Record nonces before any UI action.
func (s service) handle(p packet) packet {
	out := packet{ID: p.ID}
	raw, e := b64.DecodeString(p.Box)
	if e != nil || len(raw) < 28 || len(raw) > 2048 {
		return out
	}
	tx, e := s.d.Begin()
	if e != nil {
		return out
	}
	defer tx.Rollback()
	var enc []byte
	var kind string
	if tx.QueryRow("SELECT secret,kind FROM keys WHERE kid=? AND expires>unixepoch()", p.Kid).Scan(&enc, &kind) != nil {
		return out
	}
	key, e := protect(enc, false)
	if e != nil {
		return out
	}
	g, e := aead(key)
	if e != nil {
		return out
	}
	plain, e := g.Open(nil, nil, raw, []byte("request:"+p.Kid))
	var a action
	now := time.Now().Unix()
	if e != nil || json.Unmarshal(plain, &a) != nil || a.At < now-120 || a.At > now+120 {
		return out
	}
	if _, e = tx.Exec("DELETE FROM seen WHERE expires<unixepoch()"); e != nil {
		return out
	}
	if _, e = tx.Exec("INSERT INTO seen VALUES(?,?)", p.Kid+":"+b64.EncodeToString(raw[:12]), now+300); e != nil {
		return out
	}
	var r reply
	if kind == "pair" {
		if a.Op != "pair" {
			return out
		}
		r.Key, e = s.newKey(tx, "phone", 30*24*time.Hour)
		if e != nil {
			return out
		}
	} else if a.Op != "cards" && a.Op != "switch" && a.Op != "logout" {
		return out
	}
	if a.Op == "pair" || a.Op == "logout" {
		if _, e = tx.Exec("DELETE FROM keys WHERE kid=?", p.Kid); e != nil {
			return out
		}
	}
	if tx.Commit() != nil {
		return out
	}
	if a.Op == "cards" || a.Op == "switch" {
		r.Apps, e = s.b.apps()
		if e == nil && len(r.Apps) > 0 {
			r.App = a.App
			valid := false
			for _, app := range r.Apps {
				if app.ID == a.App {
					valid = true
				}
			}
			if a.Op == "cards" {
				if !valid {
					r.App = r.Apps[0].ID
				}
				r.Cards, e = s.b.list(r.App)
			} else if valid {
				r.Cards, e = s.b.change(a.App, a.ID, a.From, a.Action)
			} else {
				e = unsafeState
			}
		} else if e == nil {
			r.Cards = []card{}
		}
	}
	if e != nil {
		r.Error = e.Error()
	}
	if a.Op != "cards" {
		s.d.Exec("INSERT INTO audit VALUES(unixepoch(),?,?)", a.Op, e == nil)
	}
	data, _ := json.Marshal(r)
	out.Box = b64.EncodeToString(g.Seal(nil, nil, data, []byte("response:"+p.Box)))
	return out
}
