package main

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	_ "modernc.org/sqlite"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf16"
)

//go:embed bridge.ps1
var automation string

type card struct {
	Name                 string `json:"-"`
	ID, Label, Plan      string
	Current              bool
	Five, Week           int
	FiveReset, WeekReset string
}
type visible struct {
	Name, Plan, Quota string
	Current           bool
}

var unsafeState = errors.New("无法确认 CC Switch 官方账号和直连状态，请检查是否有弹窗、重名卡片或界面版本变化")
var fiveRE = regexp.MustCompile(`5\s*小时剩余\s*(\d+)%([^每]*)`)
var weekRE = regexp.MustCompile(`每周剩余\s*(\d+)%([^每]*)`)
var resetRE = regexp.MustCompile(`[0-9dhms天小时分钟]+后重置`)

func quota(re *regexp.Regexp, s string) (int, string) {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return -1, ""
	}
	n, e := strconv.Atoi(m[1])
	if e != nil || n > 100 {
		return -1, ""
	}
	return n, resetRE.FindString(m[2])
}
func rank(c card) int {
	if c.Five < 0 || c.Week < 0 {
		return -1
	}
	return min(c.Five, c.Week)
}
func ui(pid int, target, expected string) ([]visible, error) {
	cmdline := "[Console]::InputEncoding=[Text.Encoding]::UTF8;" + strings.TrimPrefix(automation, "\ufeff")
	var raw bytes.Buffer
	binary.Write(&raw, binary.LittleEndian, utf16.Encode([]rune(cmdline)))
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw.Bytes()))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	request, _ := json.Marshal(map[string]any{"pid": pid, "target": target, "expected": expected})
	cmd.Stdin = bytes.NewReader(request)
	out, e := cmd.Output()
	var rows []visible
	if e != nil || json.Unmarshal(out, &rows) != nil {
		return nil, unsafeState
	}
	return rows, nil
}

type bridge struct {
	pid int
	dir string
}

func (b bridge) list() ([]card, error) {
	rows, e := ui(b.pid, "", "")
	if e != nil {
		return nil, e
	}
	return match(b.dir, rows)
}
func match(dir string, rows []visible) ([]card, error) {
	db, e := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "cc-switch.db"))+"?mode=ro")
	if e != nil {
		return nil, e
	}
	defer db.Close()
	rs, e := db.Query("SELECT id,name,is_current FROM providers WHERE app_type='codex' AND category='official' ORDER BY id")
	if e != nil {
		return nil, unsafeState
	}
	defer rs.Close()
	var cards []card
	active := 0
	seen := map[string]bool{}
	for rs.Next() {
		var id, name string
		var current bool
		if rs.Scan(&id, &name, &current) != nil || name == "" || seen[name] {
			return nil, unsafeState
		}
		seen[name] = true
		found := 0
		for _, r := range rows {
			if name != r.Name {
				continue
			}
			found++
			if r.Current != current {
				return nil, unsafeState
			}
			if current {
				active++
			}
			c := card{Name: name, ID: hash(id)[:24], Label: "账号 " + strconv.Itoa(len(cards)+1), Current: current, Plan: r.Plan}
			if idx := strings.Index(name, "@"); idx > 0 {
				prefix := strings.FieldsFunc(name[:idx], func(r rune) bool {
					return !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._+-", r))
				})
				if len(prefix) > 0 {
					v := []rune(prefix[len(prefix)-1])
					c.Label += " · " + string(v[:min(2, len(v))]) + "•••"
				}
			}
			c.Five, c.FiveReset = quota(fiveRE, r.Quota)
			c.Week, c.WeekReset = quota(weekRE, r.Quota)
			cards = append(cards, c)
		}
		if found != 1 {
			return nil, unsafeState
		}
	}
	if rs.Err() != nil || active != 1 || len(cards) != len(rows) {
		return nil, unsafeState
	}
	sort.SliceStable(cards, func(i, j int) bool { return rank(cards[i]) > rank(cards[j]) })
	return cards, nil
}
func (b bridge) change(id, from string) ([]card, error) {
	cards, err := b.list()
	if err != nil {
		return nil, err
	}
	var target, prior string
	for _, c := range cards {
		if c.Current && c.ID == from {
			prior = c.Name
		}
		if !c.Current && c.ID == id {
			target = c.Name
		}
	}
	if target == "" || prior == "" {
		return nil, unsafeState
	}
	if _, err = ui(b.pid, target, prior); err != nil {
		return nil, err
	}
	for i := 0; i < 4; i++ {
		time.Sleep(550 * time.Millisecond)
		cards, err = b.list()
		if err == nil {
			for _, c := range cards {
				if c.ID == id && c.Current {
					return cards, nil
				}
			}
		}
	}
	return nil, errors.New("未确认切换成功，请刷新并检查 CC Switch 是否有待确认提示。不会自动重试切换。")
}
