package remote

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed windows/bridge.ps1
var automation string

type Card struct {
	View                                         string
	Modes                                        []string
	Mode                                         string `json:",omitempty"`
	Badges                                       []string
	Name                                         string `json:"-"`
	ID, Label, Plan, Action, Status, Hint, Quota string
	Official, CanDirect                          bool
	Current                                      bool
	Five, Week                                   int
	FiveReset, WeekReset                         string
}
type VisibleCard struct {
	View                              string
	Modes                             []string
	Mode                              string
	Badges                            []string
	Name, Plan, Quota, Action, Status string
	Route                             bool
	Current                           bool
}

var ErrUnsafeState = errors.New("无法确认 CC Switch 当前应用和供应商状态，请检查是否有弹窗、重名卡片或界面版本变化")
var fiveRE = regexp.MustCompile(`5\s*小时剩余\s*(\d+)%([^每·]*)`)
var weekRE = regexp.MustCompile(`每周(?:剩余)?\s*(\d+)%([^每·]*)`)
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

func ui(pid int, app Application, view, mode, target, action string, expected []string) ([]VisibleCard, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", "[Console]::InputEncoding=[Text.Encoding]::UTF8; $data=[Console]::In.ReadToEnd()|ConvertFrom-Json; & ([scriptblock]::Create($data.script)) $data.request")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	request, _ := json.Marshal(map[string]any{"script": strings.TrimPrefix(automation, "\ufeff"), "request": map[string]any{"view": view, "mode": mode, "pid": pid, "labels": strings.Split(app.Tabs, "|"), "action": action, "target": target, "expected": expected}})
	cmd.Stdin = bytes.NewReader(request)
	out, e := cmd.Output()
	var rows []VisibleCard
	if e != nil || json.Unmarshal(out, &rows) != nil {
		return nil, ErrUnsafeState
	}
	return rows, nil
}

type Bridge struct {
	pid int
	dir string
}

func NewBridge(pid int, dir string) Bridge {
	return Bridge{pid: pid, dir: dir}
}

type Application struct {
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

func (b Bridge) Apps() ([]Application, error) {
	data, e := os.ReadFile(filepath.Join(b.dir, "settings.json"))
	var cfg struct{ VisibleApps map[string]bool }
	if e != nil || json.Unmarshal(data, &cfg) != nil {
		return nil, ErrUnsafeState
	}
	db, e := database(b.dir)
	if e != nil {
		return nil, ErrUnsafeState
	}
	defer db.Close()
	rs, e := db.Query("SELECT app_type,count(*) FROM providers GROUP BY app_type ORDER BY app_type='codex' DESC,app_type")
	if e != nil {
		return nil, ErrUnsafeState
	}
	defer rs.Close()
	apps := []Application{}
	for rs.Next() {
		var a Application
		if rs.Scan(&a.ID, &a.Count) != nil {
			return nil, ErrUnsafeState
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

func (b Bridge) Selected(id string) (Application, error) {
	apps, e := b.Apps()
	if e != nil {
		return Application{}, e
	}
	for _, a := range apps {
		if a.ID == id || id == "" {
			return a, nil
		}
	}
	return Application{}, errors.New("应用未启用或尚未配置供应商")
}

func (b Bridge) List(id, view string) ([]Card, error) {
	app, e := b.Selected(id)
	if e != nil {
		return nil, e
	}
	rows, e := ui(b.pid, app, view, "", "", "", nil)
	if e != nil {
		return nil, e
	}
	return MatchCards(b.dir, app.ID, rows)
}

var sensitive = regexp.MustCompile(`(?i)(https?://|sk-|[a-z0-9_-]{28,})`)

// Mirrors SwitchModePanel's blockedFromRouting for a preview. Only boolean
// configuration checks leave SQLite. Actual activation still requires the
// requested provider to be uniquely selectable in the native dialog.
func routeBlocked(db *sql.DB, app, id string, official bool) bool {
	if app == "agy" && !official {
		var blocked bool
		err := db.QueryRow(`SELECT trim(coalesce(json_extract(settings_config,'$.env.GEMINI_API_KEY'),''))=''
    OR trim(coalesce(json_extract(settings_config,'$.gateway.caCertPath'),''))<>''
    FROM providers WHERE app_type=? AND id=?`, app, id).Scan(&blocked)
		return err != nil || blocked
	}
	if !official {
		return false
	}
	if app != "codex" {
		return true
	}
	if id == "codex-official" {
		return false
	}
	var allowed bool
	err := db.QueryRow(`SELECT coalesce(json_type(settings_config,'$.auth')='object' AND (
    trim(coalesce(json_extract(settings_config,'$.auth.OPENAI_API_KEY'),''))=''
    OR (json_extract(meta,'$.authBinding.source')='managed_account'
       AND json_extract(meta,'$.authBinding.authProvider')='codex_oauth'
       AND trim(coalesce(json_extract(meta,'$.authBinding.accountId'),''))<>'')),0)
    FROM providers WHERE app_type=? AND id=?`, app, id).Scan(&allowed)
	return err != nil || !allowed
}

func MatchCards(dir, app string, rows []VisibleCard) ([]Card, error) {
	db, e := database(dir)
	if e != nil {
		return nil, ErrUnsafeState
	}
	defer db.Close()
	rs, e := db.Query("SELECT id,name,coalesce(category,''),is_current FROM providers WHERE app_type=? ORDER BY id", app)
	if e != nil {
		return nil, ErrUnsafeState
	}
	defer rs.Close()
	var cards []Card
	order := map[string]int{}
	for i, r := range rows {
		order[r.Name] = i
	}
	seen := map[string]bool{}
	for rs.Next() {
		var id, name, category string
		var current bool
		if rs.Scan(&id, &name, &category, &current) != nil || name == "" || seen[name] {
			return nil, ErrUnsafeState
		}
		seen[name] = true
		c := Card{Name: name, ID: hash(app + "\x00" + id)[:24], Label: name, Five: -1, Week: -1, Current: current}
		c.Official = category == "official"
		if sensitive.MatchString(name) {
			c.Label = "供应商 " + strconv.Itoa(len(cards)+1)
		}
		found := false
		for _, r := range rows {
			if r.Name != name {
				continue
			}
			if found {
				return nil, ErrUnsafeState
			}
			found = true
			if (r.Status == "使用中" && !current) || (r.Action == "切换" && current) {
				return nil, ErrUnsafeState
			}
			c.Mode, c.View, c.Modes = r.Mode, r.View, r.Modes
			c.Plan = r.Plan
			for _, badge := range r.Badges {
				if badge == "官方" {
					c.Official = true
				} else {
					c.Badges = append(c.Badges, badge)
				}
			}
			c.Current = r.Current
			c.Status = r.Status
			c.Action = r.Action
			if r.Route {
				c.Hint = "需要路由"
				c.CanDirect = app != "claude-desktop" && r.Action == "开启路由" && !r.Current
			}
			if (c.Action == "开始路由" || c.Action == "切换到聚合模式") && routeBlocked(db, app, id, c.Official) {
				c.Action = ""
				c.Hint = "仅支持直连"
			}
			if c.Action == "" && !c.Current && c.Hint == "" && len(c.Badges) == 0 {
				c.Hint = "请在电脑端操作"
			}
			if len(r.Quota) <= 768 && !sensitive.MatchString(r.Quota) && !strings.Contains(r.Quota, "@") {
				c.Quota = r.Quota
			}
			c.Five, c.FiveReset = quota(fiveRE, c.Quota)
			c.Week, c.WeekReset = quota(weekRE, c.Quota)
		}
		if !found {
			c.Hint = "未在卡片列表中找到"
		}
		cards = append(cards, c)
	}
	if rs.Err() != nil || len(cards) == 0 {
		return nil, ErrUnsafeState
	}
	sort.SliceStable(cards, func(i, j int) bool {
		a, ok := order[cards[i].Name]
		b, other := order[cards[j].Name]
		return ok && (!other || a < b)
	})
	return cards, nil
}

func (c Card) Allows(op string) bool {
	if (op == "开始路由" && (c.View != "路由" || c.Mode == c.View)) || (op == "切换到聚合模式" && (c.View != "聚合" || c.Mode == c.View)) {
		return false
	}
	if c.Current || c.Action == "" {
		return false
	}
	if op == "仍然直连切换" {
		return c.CanDirect && c.Action == "开启路由"
	}
	return op == c.Action
}

func (c Card) Confirms(op string) bool {
	if !c.Current {
		return false
	}
	switch op {
	case "切换到聚合模式":
		return c.Mode == "聚合" && c.Status == "当前默认"
	case "开始路由":
		return c.Mode == "路由" && c.Status == "路由中"
	case "开启路由", "路由到此":
		return c.Status == "路由中"
	case "仍然直连切换", "回到直连并使用":
		return c.Status == "使用中"
	}
	return true
}

func (b Bridge) Change(appID, id, from, op, view, mode string) ([]Card, error) {
	app, err := b.Selected(appID)
	if err != nil {
		return nil, err
	}
	cards, err := b.List(app.ID, "check")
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
		if c.ID == id && c.Mode == mode && c.View == view && c.Allows(op) {
			target = c.Name
		}
	}
	if target == "" || prior != from {
		return nil, ErrUnsafeState
	}
	if _, err = ui(b.pid, app, view, mode, target, op, expected); err != nil {
		return nil, err
	}
	for i := 0; i < 4; i++ {
		time.Sleep(550 * time.Millisecond)
		cards, err = b.List(app.ID, "check")
		if err == nil {
			for _, c := range cards {
				if c.ID == id && c.Confirms(op) {
					return cards, nil
				}
			}
		}
	}
	return nil, errors.New("操作未确认，请刷新或检查 CC Switch 弹窗。不会自动重试。")
}
