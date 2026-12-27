package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/skip2/go-qrcode"
	"golang.org/x/sys/windows"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type config struct {
	URL, Host string
	Protected []byte
}

func connect(ctx context.Context, endpoint string, s service, ready func()) error {
	h := http.Header{"Authorization": []string{"Bearer " + s.secret}}
	dial := *websocket.DefaultDialer
	dial.HandshakeTimeout = 12 * time.Second
	c, res, err := dial.DialContext(ctx, endpoint, h)
	if err != nil {
		if res != nil {
			return fmt.Errorf("worker HTTP %d", res.StatusCode)
		}
		return err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetReadLimit(8192)
	ready()
	done := make(chan struct{})
	defer close(done)
	incoming := make(chan packet, 1)
	go func() {
		defer close(incoming)
		for {
			c.SetReadDeadline(time.Now().Add(85 * time.Second))
			_, raw, err := c.ReadMessage()
			if err != nil {
				return
			}
			if string(raw) == "pong" {
				continue
			}
			var p packet
			if json.Unmarshal(raw, &p) != nil || len(p.ID) != 36 {
				return
			}
			select {
			case incoming <- p:
			case <-done:
				return
			}
		}
	}()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			c.SetWriteDeadline(time.Now().Add(6 * time.Second))
			if err = c.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
				return err
			}
		case p, ok := <-incoming:
			if !ok {
				return fmt.Errorf("connection closed")
			}
			response := s.handle(p)
			c.SetWriteDeadline(time.Now().Add(6 * time.Second))
			if err = c.WriteJSON(response); err != nil {
				return err
			}
		}
	}
}

func main() {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "CCRemote")
	os.MkdirAll(dir, 0700)
	f, e := os.OpenFile(filepath.Join(dir, "status.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if e == nil {
		log.SetOutput(f)
		defer f.Close()
	}
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if mode == "" || mode == "setup" || mode == "remove" || mode == "purge" || mode == "configure" {
		if err := setup(mode); err != nil {
			log.Fatal(err)
		}
		return
	}
	data, e := os.ReadFile(filepath.Join(dir, "worker.json"))
	var cfg config
	if e != nil || json.Unmarshal(data, &cfg) != nil {
		log.Fatal("worker.json missing or invalid")
	}
	exe = cfg.Host
	if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Base(exe), "cc-switch.exe") {
		log.Fatal("invalid CC Switch path")
	}
	if mode == "launch" {
		cmd := exec.Command(exe)
		cmd.Dir = filepath.Dir(exe)
		if err := cmd.Start(); err != nil {
			log.Fatal(err)
		}
		for i := 0; i < 60 && find() == 0; i++ {
			time.Sleep(250 * time.Millisecond)
		}
	}
	b := bridge{find(), filepath.Join(home, ".cc-switch")}
	if mode == "check" {
		apps, e := b.apps()
		if e != nil {
			log.Fatal(e)
		}
		for _, a := range apps {
			cs, err := b.list(a.ID)
			fmt.Printf("%s count=%d err=%v ", a.ID, len(cs), err)
			for _, c := range cs {
				fmt.Printf("[%s/%s/%s]", c.Status, c.Action, c.Hint)
			}
			fmt.Println()
		}
		cards, e := b.list("")
		if e != nil {
			log.Fatal(e)
		}
		fmt.Printf("providers=%d\n", len(cards))
		return
	}
	u, e := url.Parse(cfg.URL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		log.Fatal("invalid Worker URL")
	}
	d, e := openStore(filepath.Join(dir, "devices-v2.db"))
	if e != nil {
		log.Fatal(e)
	}
	defer d.Close()
	if mode == "devices" {
		rows, err := d.Query("SELECT substr(kid,1,10),datetime(expires,'unixepoch','localtime') FROM keys WHERE kind='phone' AND expires>unixepoch() ORDER BY expires DESC")
		if err != nil {
			log.Fatal(err)
		}
		defer rows.Close()
		type device struct{ Code, Expires string }
		all := []device{}
		for rows.Next() {
			var dev device
			if err = rows.Scan(&dev.Code, &dev.Expires); err != nil {
				log.Fatal(err)
			}
			all = append(all, dev)
		}
		if err = rows.Err(); err != nil {
			log.Fatal(err)
		}
		if err = json.NewEncoder(os.Stdout).Encode(all); err != nil {
			log.Fatal(err)
		}
		return
	}
	if mode == "unbind" {
		if len(os.Args) != 3 || !regexp.MustCompile("^[a-f0-9]{10}$").MatchString(os.Args[2]) {
			log.Fatal("bad device")
		}
		result, err := d.Exec("DELETE FROM keys WHERE kind='phone' AND substr(kid,1,10)=? AND (SELECT count(*) FROM keys WHERE kind='phone' AND substr(kid,1,10)=?)=1", os.Args[2], os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		if n, _ := result.RowsAffected(); n != 1 {
			log.Fatal("device changed")
		}
		return
	}
	if mode == "revoke" {
		if _, e = d.Exec("DELETE FROM keys"); e != nil {
			log.Fatal(e)
		}
		return
	}
	key, e := protect(cfg.Protected, false)
	if e != nil || !regexp.MustCompile("^[!-~]{32,128}$").Match(key) {
		log.Fatal("invalid relay key")
	}
	s := service{d, string(key), b}
	if mode == "pair" {
		token, e := s.issue()
		if e != nil {
			log.Fatal(e)
		}
		if e = qrcode.WriteFile(cfg.URL+"/#pair="+token, qrcode.Medium, 520, filepath.Join(dir, "pair.png")); e != nil {
			log.Fatal(e)
		}
		return
	}
	if b.pid == 0 {
		return
	}
	m, e := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("Local\\CCRemoteWorkersV2"))
	if e != nil {
		return
	}
	defer windows.CloseHandle(m)
	proc, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(b.pid))
	if e != nil {
		return
	}
	defer windows.CloseHandle(proc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { windows.WaitForSingleObject(proc, windows.INFINITE); cancel() }()
	go watchPanel(b.pid, cfg.URL)
	u.Scheme = "wss"
	u.Path = "/api/host"
	backoff := time.Second
	for ctx.Err() == nil {
		err := connect(ctx, u.String(), s, func() {
			backoff = time.Second
			log.Print("worker connected")
			os.WriteFile(filepath.Join(dir, "ready.pid"), []byte(fmt.Sprint(os.Getpid())), 0600)
		})
		os.Remove(filepath.Join(dir, "ready.pid"))
		if ctx.Err() != nil {
			break
		}
		log.Printf("retry in %s: %v", backoff, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}
