package main

import (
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
	rows := []visible{{Name: "A", Current: true, Quota: "5 小时剩余 80% 4h后重置 每周剩余 25%"}, {Name: "B (chris@example.com)", Quota: "5 小时剩余 60% 每周剩余 55%"}}
	cards, e := match(dir, rows)
	if e != nil || cards[0].Label != "账号 2 · ch•••" || cards[1].FiveReset != "4h后重置" {
		t.Fatal(cards, e)
	}
	rows[1].Current = true
	if _, e = match(dir, rows); e == nil {
		t.Fatal("stale")
	}
	if _, e = match(dir, append(rows[:1], rows[0])); e == nil {
		t.Fatal("duplicate")
	}
	if rank(card{Five: -1, Week: 88}) != -1 {
		t.Fatal("unknown")
	}
}
