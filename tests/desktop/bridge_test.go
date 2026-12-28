package desktop_test

import (
	"os"
	"path/filepath"
	"testing"

	"cc-remote/internal/remote"
)

func TestCards(t *testing.T) {
	dir := t.TempDir()
	d, e := remote.OpenStore(filepath.Join(dir, "cc-switch.db"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = d.Exec("CREATE TABLE providers(id,name,app_type,category,is_current INTEGER);INSERT INTO providers VALUES('a','A','codex','official',1),('b','B (chris@example.com)','codex','official',0),('c','C','codex','third_party',0)")
	d.Close()
	if e != nil {
		t.Fatal(e)
	}
	rows := []remote.VisibleCard{{Name: "C", Mode: "聚合", Action: "切换", Quota: "5 小时剩余 100% 宽裕 每周 65% · 每月 80% 7h20m后重置"}, {Name: "A", Current: true, Quota: "5 小时剩余 80% 4h后重置 每周剩余 25%"}, {Name: "B (chris@example.com)", Quota: "5 小时剩余 60% 每周剩余 55%"}}
	cards, e := remote.MatchCards(dir, "codex", rows)
	if e != nil || len(cards) != 3 || cards[0].Mode != "聚合" || cards[0].Label != "C" || cards[2].Label != "B (chris@example.com)" || !cards[2].Official || cards[1].FiveReset != "4h后重置" {
		t.Fatal(cards, e)
	}
	rows[2].Status = "使用中"
	rows[2].Current = true
	if _, e = remote.MatchCards(dir, "codex", rows); e == nil {
		t.Fatal("stale")
	}
	if _, e = remote.MatchCards(dir, "codex", append(rows[:1], rows[0])); e == nil {
		t.Fatal("duplicate")
	}
	if cards[0].Week != 65 || cards[0].WeekReset != "" {
		t.Fatal(cards[0].Week, cards[0].WeekReset)
	}
}

func TestEnabledApplications(t *testing.T) {
	dir := t.TempDir()
	d, e := remote.OpenStore(filepath.Join(dir, "cc-switch.db"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = d.Exec("CREATE TABLE providers(id,name,app_type,category,is_current INTEGER);INSERT INTO providers VALUES('a','A','claude','third_party',1),('a','A','codex','official',1),('a','A','gemini','official',1)")
	d.Close()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"visibleApps":{"claude":true,"codex":true,"gemini":false,"dsh":true}}`), 0600); e != nil {
		t.Fatal(e)
	}
	b := remote.NewBridge(0, dir)
	a, e := b.Apps()
	if e != nil || len(a) != 2 || a[0].ID != "codex" || a[1].ID != "claude" {
		t.Fatal(a, e)
	}
	if _, e = b.Selected("gemini"); e == nil {
		t.Fatal("disabled app")
	}
	row := []remote.VisibleCard{{Name: "A", Current: true, Status: "使用中"}}
	c, e := remote.MatchCards(dir, "codex", row)
	if e != nil {
		t.Fatal(e)
	}
	x, e := remote.MatchCards(dir, "claude", row)
	if e != nil || x[0].ID == c[0].ID {
		t.Fatal("provider id not scoped")
	}
}

func TestModeChoice(t *testing.T) {
	c := remote.Card{Action: "开启路由", CanDirect: true}
	if !c.Allows("仍然直连切换") || !c.Allows("开启路由") || c.Allows("切换") {
		t.Fatal("invalid routing options")
	}
	c.CanDirect = false
	if c.Allows("仍然直连切换") {
		t.Fatal("route only")
	}
	c.Current = true
	c.Status = "路由中"
	if c.Allows("开启路由") || c.Confirms("仍然直连切换") || !c.Confirms("开启路由") {
		t.Fatal("route verification")
	}
	c.Status = "使用中"
	if !c.Confirms("仍然直连切换") || c.Confirms("开启路由") {
		t.Fatal("direct verification")
	}
}

func TestModeActivation(t *testing.T) {
	for _, x := range []struct{ view, action, status string }{{"路由", "开始路由", "路由中"}, {"聚合", "切换到聚合模式", "当前默认"}} {
		c := remote.Card{Mode: "直连", View: x.view, Action: x.action}
		if !c.Allows(x.action) {
			t.Fatal("missing choice", x.view)
		}
		c.Current = true
		c.Status = x.status
		if c.Confirms(x.action) {
			t.Fatal("inactive mode accepted")
		}
		c.Mode = x.view
		if !c.Confirms(x.action) {
			t.Fatal("activation not recognized")
		}
		c.Current = false
		if c.Allows(x.action) {
			t.Fatal("duplicate activation")
		}
	}
}

func TestPreviewEligibility(t *testing.T) {
	dir := t.TempDir()
	db, err := remote.OpenStore(filepath.Join(dir, "cc-switch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE providers(id,name,app_type,category,is_current INTEGER,settings_config,meta);
 INSERT INTO providers VALUES
 ('codex-official','Login','codex','official',0,'{}','{}'),
 ('key','Key','codex','official',0,'{"auth":{"OPENAI_API_KEY":"example"}}','{}'),
 ('managed','Managed','codex','official',0,'{"auth":{"OPENAI_API_KEY":"example"}}','{"authBinding":{"source":"managed_account","authProvider":"codex_oauth","accountId":"sample"}}'),
 ('official','Login','claude','official',0,'{}','{}'),
 ('third','Third','claude','third_party',0,'{}','{}'),
 ('ca','Cert','agy','third_party',0,'{"env":{"GEMINI_API_KEY":"example"},"gateway":{"caCertPath":"custom"}}','{}'),
 ('empty','Empty','agy','third_party',0,'{}','{}'),
 ('gateway','Gateway','agy','third_party',0,'{"env":{"GEMINI_API_KEY":"example"}}','{}')`)
	if err != nil {
		t.Fatal(err)
	}
	for app, want := range map[string]map[string]bool{
		"codex":  {"Login": true, "Key": false, "Managed": true},
		"claude": {"Login": false, "Third": true},
		"agy":    {"Cert": false, "Empty": false, "Gateway": true},
	} {
		for _, op := range []string{"开始路由", "切换到聚合模式"} {
			var rows []remote.VisibleCard
			for name := range want {
				rows = append(rows, remote.VisibleCard{Name: name, Action: op})
			}
			cards, err := remote.MatchCards(dir, app, rows)
			if err != nil || len(cards) != len(want) {
				t.Fatal(app, err)
			}
			for _, c := range cards {
				if (c.Action == op) != want[c.Name] {
					t.Errorf("%s %s %s", app, c.Name, op)
				}
			}
		}
	}
}
