package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCards(t *testing.T) {
	dir := t.TempDir()
	d, e := openStore(filepath.Join(dir, "cc-switch.db"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = d.Exec("CREATE TABLE providers(id,name,app_type,category,is_current INTEGER);INSERT INTO providers VALUES('a','A','codex','official',1),('b','B (chris@example.com)','codex','official',0),('c','C','codex','third_party',0)")
	d.Close()
	if e != nil {
		t.Fatal(e)
	}
	rows := []visible{{Name: "C", Action: "切换"}, {Name: "A", Current: true, Quota: "5 小时剩余 80% 4h后重置 每周剩余 25%"}, {Name: "B (chris@example.com)", Quota: "5 小时剩余 60% 每周剩余 55%"}}
	cards, e := match(dir, "codex", rows)
	if e != nil || len(cards) != 3 || cards[0].Label != "C" || cards[2].Label != "B (chris@example.com)" || !cards[2].Official || cards[1].FiveReset != "4h后重置" {
		t.Fatal(cards, e)
	}
	rows[2].Status = "使用中"
	rows[2].Current = true
	if _, e = match(dir, "codex", rows); e == nil {
		t.Fatal("stale")
	}
	if _, e = match(dir, "codex", append(rows[:1], rows[0])); e == nil {
		t.Fatal("duplicate")
	}
	if n, reset := quota(weekRE, "5 小时剩余 100% 宽裕 每周 65% · 每月 80% 7h20m后重置"); n != 65 || reset != "" {
		t.Fatal(n, reset)
	}
}

func TestEnabledApplications(t *testing.T) {
	dir := t.TempDir()
	d, e := openStore(filepath.Join(dir, "cc-switch.db"))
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
	b := bridge{dir: dir}
	a, e := b.apps()
	if e != nil || len(a) != 2 || a[0].ID != "codex" || a[1].ID != "claude" {
		t.Fatal(a, e)
	}
	if _, e = b.selected("gemini"); e == nil {
		t.Fatal("disabled app")
	}
	row := []visible{{Name: "A", Current: true, Status: "使用中"}}
	c, e := match(dir, "codex", row)
	if e != nil {
		t.Fatal(e)
	}
	x, e := match(dir, "claude", row)
	if e != nil || x[0].ID == c[0].ID {
		t.Fatal("provider id not scoped")
	}
}

func TestModeChoice(t *testing.T) {
	c := card{Action: "开启路由", CanDirect: true}
	if !c.allows("仍然直连切换") || !c.allows("开启路由") || c.allows("切换") {
		t.Fatal("invalid routing options")
	}
	c.CanDirect = false
	if c.allows("仍然直连切换") {
		t.Fatal("route only")
	}
	c.Current = true
	c.Status = "路由中"
	if c.allows("开启路由") || c.confirms("仍然直连切换") || !c.confirms("开启路由") {
		t.Fatal("route verification")
	}
	c.Status = "使用中"
	if !c.confirms("仍然直连切换") || c.confirms("开启路由") {
		t.Fatal("direct verification")
	}
}
