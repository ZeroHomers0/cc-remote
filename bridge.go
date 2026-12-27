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
	Name                                  string `json:"-"`
	ID, Label, Plan, Action, Status, Hint string
	Current                               bool
	Five, Week                            int
	FiveReset, WeekReset                  string
}
type visible struct {
	Name, Plan, Quota, Action, Status string
	Route                             bool
	Current                           bool
}

var unsafeState = errors.New("无法确认 CC Switch 当前应用和供应商状态，请检查是否有弹窗、重名卡片或界面版本变化")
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
func ui(pid int, app application, target, action string, expected []string) ([]visible, error) {
	cmdline := "[Console]::InputEncoding=[Text.Encoding]::UTF8;" + strings.TrimPrefix(automation, "\ufeff")
	var raw bytes.Buffer
	binary.Write(&raw, binary.LittleEndian, utf16.Encode([]rune(cmdline)))
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw.Bytes()))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	request, _ := json.Marshal(map[string]any{"pid": pid, "labels": strings.Split(app.Tabs, "|"), "action": action, "target": target, "expected": expected})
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

type application struct {
	ID, Label string
	Count     int
	Tabs      string `json:"-"`
}

var labels = map[string]string{
	"codex": "Codex", "claude": "Claude Code|Claude", "claude-desktop": "Claude Desktop", "gemini": "Gemini CLI|Gemini", "grokbuild": "Grok Build", "opencode": "OpenCode", "openclaw": "OpenClaw", "hermes": "Hermes|Hermes Agent", "dsh": "DeepSeek Harness", "kimi": "Kimi Code|Kimi CLI", "mcode": "MiniMax Code", "pi": "Pi", "workbuddy": "WorkBuddy", "codebuddy": "CodeBuddy CLI", "zcode": "ZCode", "qoder": "Qoder CLI", "agy": "Antigravity|Antigravity CLI", "omp": "Oh My Pi", "copilot": "Copilot CLI|GitHub Copilot CLI",
}

func database(dir string) (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "cc-switch.db"))+"?mode=ro")
}
func (b bridge) apps() ([]application, error) {
	data, e := os.ReadFile(filepath.Join(b.dir, "settings.json"))
	var cfg struct{ VisibleApps map[string]bool }
	if e != nil || json.Unmarshal(data, &cfg) != nil {
		return nil, unsafeState
	}
	db, e := database(b.dir)
	if e != nil {
		return nil, unsafeState
	}
	defer db.Close()
	rs, e := db.Query("SELECT app_type,count(*) FROM providers GROUP BY app_type ORDER BY app_type='codex' DESC,app_type")
	if e != nil {
		return nil, unsafeState
	}
	defer rs.Close()
	apps := []application{}
	for rs.Next() {
		var a application
		if rs.Scan(&a.ID, &a.Count) != nil {
			return nil, unsafeState
		}
		if !cfg.VisibleApps[a.ID] || labels[a.ID] == "" {
			continue
		}
		a.Tabs = labels[a.ID]
		a.Label = strings.Split(a.Tabs, "|")[0]
		apps = append(apps, a)
	}
	return apps, rs.Err()
}
func (b bridge) selected(id string) (application, error) {
	apps, e := b.apps()
	if e != nil {
		return application{}, e
	}
	for _, a := range apps {
		if a.ID == id || id == "" {
			return a, nil
		}
	}
	return application{}, errors.New("应用未启用或尚未配置供应商")
}
func (b bridge) list(id string) ([]card, error) {
	app, e := b.selected(id)
	if e != nil {
		return nil, e
	}
	rows, e := ui(b.pid, app, "", "", nil)
	if e != nil {
		return nil, e
	}
	return match(b.dir, app.ID, rows)
}

var sensitive = regexp.MustCompile(`(?i)(https?://|sk-|[a-z0-9_-]{28,})`)

func match(dir, app string, rows []visible) ([]card, error) {
	db, e := database(dir)
	if e != nil {
		return nil, unsafeState
	}
	defer db.Close()
	rs, e := db.Query("SELECT id,name,coalesce(category,''),is_current FROM providers WHERE app_type=? ORDER BY id", app)
	if e != nil {
		return nil, unsafeState
	}
	defer rs.Close()
	var cards []card
	official := 0
	seen := map[string]bool{}
	for rs.Next() {
		var id, name, category string
		var current bool
		if rs.Scan(&id, &name, &category, &current) != nil || name == "" || seen[name] {
			return nil, unsafeState
		}
		seen[name] = true
		c := card{Name: name, ID: hash(app + "\x00" + id)[:24], Label: name, Five: -1, Week: -1, Current: current}
		if category == "official" {
			official++
		}
		if app == "codex" && category == "official" {
			c.Label = "账号 " + strconv.Itoa(official)
		}
		if sensitive.MatchString(name) || strings.Contains(name, "@") {
			if c.Label == name {
				c.Label = "供应商 " + strconv.Itoa(len(cards)+1)
			}
			if idx := strings.Index(name, "@"); idx > 0 {
				prefix := strings.FieldsFunc(name[:idx], func(r rune) bool {
					return !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._+-", r))
				})
				if len(prefix) > 0 {
					v := []rune(prefix[len(prefix)-1])
					c.Label += " · " + string(v[:min(2, len(v))]) + "•••"
				}
			}
		}
		found := false
		for _, r := range rows {
			if r.Name != name {
				continue
			}
			if found {
				return nil, unsafeState
			}
			found = true
			if (r.Status == "使用中" && !current) || (r.Action == "切换" && current) {
				return nil, unsafeState
			}
			c.Plan = r.Plan
			c.Current = r.Current
			c.Status = r.Status
			c.Action = r.Action
			if r.Route {
				c.Hint = "需要路由"
			}
			if c.Action == "" && !c.Current && c.Hint == "" {
				c.Hint = "请在电脑端操作"
			}
			c.Five, c.FiveReset = quota(fiveRE, r.Quota)
			c.Week, c.WeekReset = quota(weekRE, r.Quota)
		}
		if !found {
			c.Hint = "未在卡片列表中找到"
		}
		cards = append(cards, c)
	}
	if rs.Err() != nil || len(cards) == 0 {
		return nil, unsafeState
	}
	sort.SliceStable(cards, func(i, j int) bool { return rank(cards[i]) > rank(cards[j]) })
	return cards, nil
}
func (b bridge) change(appID, id, from, op string) ([]card, error) {
	app, err := b.selected(appID)
	if err != nil {
		return nil, err
	}
	cards, err := b.list(app.ID)
	if err != nil {
		return nil, err
	}
	var target, prior string
	expected := []string{}
	for _, c := range cards {
		if c.Current {
			if prior == "" {
				prior = c.ID
			}
			expected = append(expected, c.Name)
		}
		if !c.Current && c.ID == id && c.Action != "" && op == c.Action {
			target = c.Name
		}
	}
	if target == "" || prior != from {
		return nil, unsafeState
	}
	if _, err = ui(b.pid, app, target, op, expected); err != nil {
		return nil, err
	}
	for i := 0; i < 4; i++ {
		time.Sleep(550 * time.Millisecond)
		cards, err = b.list(app.ID)
		if err == nil {
			for _, c := range cards {
				if c.ID == id && c.Current && ((op != "开启路由" && op != "路由到此") || c.Status == "路由中") && (op != "回到直连并使用" || c.Status == "使用中") {
					return cards, nil
				}
			}
		}
	}
	return nil, errors.New("操作未确认，请刷新或检查 CC Switch 弹窗。不会自动重试。")
}
