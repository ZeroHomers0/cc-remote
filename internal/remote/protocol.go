package remote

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
	"time"
)

func hash(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }

type Controller interface {
	Apps() ([]Application, error)
	List(string, string) ([]Card, error)
	Change(string, string, string, string, string, string) ([]Card, error)
}
type Service struct {
	d        *sql.DB
	secret   string
	b        Controller
	onPaired func()
}

func NewService(db *sql.DB, secret string, backend Controller) Service {
	return Service{d: db, secret: secret, b: backend}
}

var b64 = base64.RawURLEncoding

type Packet struct {
	ID  string `json:"id"`
	Kid string `json:"kid,omitempty"`
	Box string `json:"box"`
}
type Request struct {
	Op, ID, From, App, Action, View, Mode string
	At                                    int64
}
type Reply struct {
	Expires    int64 `json:",omitempty"`
	Key, Error string
	Cards      []Card
	Apps       []Application
	App        string
}

func (s Service) newKey(tx *sql.Tx, kind string, ttl time.Duration) (string, error) {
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

func (s Service) Issue() (string, error) {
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
func (s Service) Handle(p Packet) Packet {
	out := Packet{ID: p.ID}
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
	var expires int64
	if tx.QueryRow("SELECT secret,kind,expires FROM keys WHERE kid=? AND expires>unixepoch()", p.Kid).Scan(&enc, &kind, &expires) != nil {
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
	var a Request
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
	var r Reply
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
	if a.Op == "pair" && s.onPaired != nil {
		s.onPaired()
	}
	if a.Op == "cards" || a.Op == "switch" {
		r.Expires = expires
		r.Apps, e = s.b.Apps()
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
				switch a.View {
				case "", "直连", "路由", "聚合":
					r.Cards, e = s.b.List(r.App, a.View)
				default:
					e = ErrUnsafeState
				}
			} else if valid {
				r.Cards, e = s.b.Change(a.App, a.ID, a.From, a.Action, a.View, a.Mode)
			} else {
				e = ErrUnsafeState
			}
		} else if e == nil && a.Op == "switch" {
			e = ErrUnsafeState
		} else if e == nil {
			r.Cards = []Card{}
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
