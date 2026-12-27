package desktop_test

import "cc-remote/internal/remote"

type fake struct{ switched bool }

func (f *fake) Apps() ([]remote.Application, error) {
	return []remote.Application{
		{ID: "codex", Label: "Codex", Count: 2},
		{ID: "claude", Label: "Claude Code", Count: 3},
	}, nil
}

func (f *fake) List(app string) ([]remote.Card, error) {
	if app == "claude" {
		return []remote.Card{
			{ID: "x", Label: "DeepSeek", Badges: []string{"协议不同"}, Quota: "每周已用 92%", Current: true, Five: -1, Week: -1},
			{ID: "y", Label: "OpenCode Go", CanDirect: true, Quota: "5 小时剩余 100% 宽裕 每周 65% · 每月 80% 7h20m后重置", Action: "开启路由", Hint: "需要路由", Five: -1, Week: -1},
			{ID: "z", Label: "Command Code", Quota: "每月已用完", Five: -1, Week: -1},
		}, nil
	}
	return []remote.Card{
		{ID: "a", Official: true, Label: "OpenAI Official", Current: !f.switched, Plan: "Plus", Five: 59, Week: 70, FiveReset: "4h07m后重置", WeekReset: "6d10h后重置"},
		{ID: "b", Action: "切换", Official: true, Label: "OpenAI Official (chris@example.com)", Current: f.switched, Plan: "Plus", Five: 100, Week: 69, WeekReset: "6d09h后重置"},
	}, nil
}

func (f *fake) Change(app, id, from, op string) ([]remote.Card, error) {
	if app == "claude" && id == "y" && from == "x" && (op == "开启路由" || op == "仍然直连切换") {
		cards, _ := f.List(app)
		cards[0].Current = false
		cards[1].Current = true
		cards[1].Status = map[string]string{"开启路由": "路由中", "仍然直连切换": "使用中"}[op]
		return cards, nil
	}
	if app != "codex" || op != "切换" || f.switched || from != "a" || id != "b" {
		return nil, remote.ErrUnsafeState
	}
	f.switched = true
	return f.List(app)
}
