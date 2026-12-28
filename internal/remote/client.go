package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"golang.org/x/sys/windows"
)

type config struct {
	URL, Host string
	Protected []byte
}

func Run() {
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
	if mode == "launch" && find() == 0 {
		cmd := exec.Command(exe)
		cmd.Dir = filepath.Dir(exe)
		if err := cmd.Start(); err != nil {
			log.Fatal(err)
		}
		for i := 0; i < 60 && find() == 0; i++ {
			time.Sleep(250 * time.Millisecond)
		}
	}
	b := NewBridge(find(), filepath.Join(home, ".cc-switch"))
	if mode == "check" {
		apps, e := b.Apps()
		if e != nil {
			log.Fatal(e)
		}
		for _, a := range apps {
			cs, err := b.List(a.ID, "")
			fmt.Printf("%s count=%d err=%v ", a.ID, len(cs), err)
			for _, c := range cs {
				fmt.Printf("[%s/%s/%s]", c.Status, c.Action, c.Hint)
			}
			fmt.Println()
		}
		cards, e := b.List("", "")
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
	d, e := OpenStore(filepath.Join(dir, "devices-v2.db"))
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
	qrPath := filepath.Join(dir, "pair.png")
	if mode == "revoke" {
		if _, e = d.Exec("DELETE FROM keys"); e != nil {
			log.Fatal(e)
		}
		_ = os.Remove(qrPath)
		return
	}
	key, e := protect(cfg.Protected, false)
	if e != nil || !regexp.MustCompile("^[!-~]{32,128}$").Match(key) {
		log.Fatal("invalid relay key")
	}
	s := NewService(d, string(key), b)
	s.onPaired = func() {
		// Do not remove the image if a newer invitation has already been issued.
		var pending bool
		if d.QueryRow("SELECT EXISTS(SELECT 1 FROM keys WHERE kind='pair')").Scan(&pending) == nil && !pending {
			_ = os.Remove(qrPath)
		}
	}
	if mode == "pair" {
		token, e := s.Issue()
		if e != nil {
			log.Fatal(e)
		}
		fragment := "/#pair=" + token
		if id := computerID(string(key)); id != "" {
			name, _ := os.Hostname()
			fragment += "&computer=" + id + "&name=" + url.QueryEscape(name)
		}
		if e = qrcode.WriteFile(cfg.URL+fragment, qrcode.Medium, 520, qrPath); e != nil {
			log.Fatal(e)
		}
		return
	}
	m, e := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("Local\\CCRemoteWorkersV2"))
	if m != 0 {
		defer windows.CloseHandle(m)
	}
	if e != nil {
		return
	}
	os.Remove(filepath.Join(dir, "ready.pid"))
	u.Scheme = "wss"
	u.Path = "/api/host"
	first := mode == "run-pair"
	for {
		if pid := find(); pid != 0 {
			s.b = NewBridge(pid, filepath.Join(home, ".cc-switch"))
			followHost(pid, dir, cfg.URL, u.String(), s, first)
			first = false
		}
		time.Sleep(2 * time.Second)
	}
}

func followHost(pid int, dir, site, endpoint string, s Service, first bool) {
	proc, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if e != nil {
		return
	}
	defer windows.CloseHandle(proc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { windows.WaitForSingleObject(proc, windows.INFINITE); cancel() }()
	go watchPanel(ctx, pid, site, first)
	backoff := time.Second
	for ctx.Err() == nil {
		err := Connect(ctx, endpoint, s, func() {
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
