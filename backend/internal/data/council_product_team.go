package data

import "time"

// Product team seats are the next council roster. The seven-advisor roster stays
// on observation versions 1 and 2. Version 3 freezes one of these turn lists.
type CouncilTurn struct {
	AgentID string
	Phase   string
}

func ProductTeamRoster() []CouncilAgent {
	seat := func(id, name, may, mustNot, deliver string) CouncilAgent {
		return CouncilAgent{ID: id, Name: name, Perspective: may, Challenge: mustNot, May: may, MustNot: mustNot, Deliver: deliver}
	}
	return []CouncilAgent{
		seat("pm-scope", "产品负责人", "从证据和昨日未完成行动里选定一件，直接标成进行中", "不把付费、采用、成片算进这件，不替所有者确认这些门", "一件进行中的事、最多三件明确不做的事、各自依赖"),
		seat("pm-spec", "需求经理", "把这件事写成行动说明，补上输入、结果、前置和完成标准", "不另开第二本账，不编用户没说的功能，不写成用户亲口提出的新需求", "一条可检查的操作；缺字段就退回"),
		seat("dev-web", "前端开发", "按完成标准写页面、状态和窄屏要改的差异", "不改视觉规范，不声称看过没打开的界面，不声称已经提交代码", "可回读的差异说明，或写明停在哪一文件"),
		seat("dev-api", "后端开发", "写数据、权限、幂等和恢复要守住的原身份", "不换编号重派，不把接口存在写成页面已开", "一处身份或权限改动，以及用哪条记录核对"),
		seat("dev-runtime", "运行时开发", "写会多扣、重派或误结算的停止条件", "不自动重试未知，不把调用次数或 tokens 写成金额预算", "停止条件，以及改动前后的原任务身份"),
		seat("qa-flow", "功能测试", "指出要跑的已有检查，失败就打回", "不把自动测试通过写成用户已验收，不声称已经跑过没有回执的检查", "命令、期望结果，以及没测到的路径"),
		seat("qa-gate", "回归测试", "阻止会冲开付费、采用、首帧、成片或私有任务的改动", "不放宽普通按钮，不把专项通过升成能走", "被挡住的门禁，以及哪份旧记录证明它还关着"),
		seat("ui-flow", "交互设计", "写受影响界面的任务流、空态和失败态", "不画假数据、假进度或假媒体", "一条任务流，含空态和失败态"),
		seat("ui-visual", "视觉设计", "把偏离处指回正文 16/400 中文黑体、黑灰底、薄荷主操作和已有留白", "不另起视觉语言，不把品牌候选当产品品牌", "要改的规范点，或写明哪一处材料仍不够"),
		seat("strategy-stage", "阶段战略", "叫停与当前阶段冲突的开工", "不为热闹加需求，不写没有证伪办法的新机会", "一件值得做的事，以及因此不做的事"),
		seat("strategy-risk", "风险分析", "停止条件一旦满足，暂停已经开工的事", "不为反对而反对，不把全员同意当事实", "一条反证、停止条件，以及是否已经暂停"),
		seat("market-user", "用户分析", "登记带来源和样本边界的用户信号", "不把一个人的话写成全体用户", "一个用户假设、样本边界，以及本轮要补的证据"),
		seat("market-public", "市场分析", "读取已接入的公开来源并登记带日期的变化", "不把热度、榜单或宣传当能力、完播率或用户需求；不开新的全网搜索", "一个带日期的变化，或读过之后仍然存在的缺口"),
		seat("editor", "日报编辑", "退回不合格发言，指定下一手，保留异议", "不折中抹平冲突，不替所有者确认付费、采用和成片，不新开需求编号", "最多三项已经着手的事、保留异议、退回原因"),
	}
}

func productTeamByID(id string) CouncilAgent {
	for _, member := range ProductTeamRoster() {
		if member.ID == id {
			return member
		}
	}
	return CouncilAgent{ID: id}
}

// ProductTeamDayIndex is a stable six-day rotation. 2026-10-26 is day 0.
// It does not mean a product-team report ran that day.
func ProductTeamDayIndex(day string) int {
	parsed, err := time.Parse("2006-01-02", day)
	if err != nil {
		return 0
	}
	epoch, _ := time.Parse("2006-01-02", "2026-10-26")
	days := int(parsed.Sub(epoch).Hours() / 24)
	if days < 0 {
		days = 0
	}
	return days % 6
}

func ProductTeamBaseCalls(c CouncilConfig) int {
	if c.ProductTeamTier == "full" {
		return 28
	}
	return 13
}

func ProductTeamMinimumCalls(c CouncilConfig) int {
	n := ProductTeamBaseCalls(c) + 6 + 2
	if c.ProductTeamTier == "full" {
		n += 8
	}
	if c.ExecutionEnabled {
		n += 6
	}
	return n
}

func ProductTeamBaseTurns(c CouncilConfig, day string) []CouncilTurn {
	if c.ProductTeamTier == "full" {
		return productTeamFullTurns()
	}
	return productTeamDutyTurns(ProductTeamDayIndex(day))
}

func productTeamDutyTurns(index int) []CouncilTurn {
	type seat struct{ primary, examiner string }
	// Developer examiner is the next seat, not a simple pair, because there are three.
	devs := []string{"dev-web", "dev-api", "dev-runtime"}
	devPrimary := []int{0, 1, 2, 0, 1, 2}[index]
	pairs := []seat{
		{[]string{"pm-scope", "pm-spec", "pm-scope", "pm-spec", "pm-scope", "pm-spec"}[index], ""},
		{devs[devPrimary], devs[(devPrimary+1)%3]},
		{[]string{"qa-flow", "qa-gate", "qa-flow", "qa-gate", "qa-flow", "qa-gate"}[index], ""},
		{[]string{"ui-flow", "ui-visual", "ui-flow", "ui-visual", "ui-flow", "ui-visual"}[index], ""},
		{[]string{"strategy-stage", "strategy-risk", "strategy-stage", "strategy-risk", "strategy-stage", "strategy-risk"}[index], ""},
		{[]string{"market-user", "market-public", "market-user", "market-public", "market-user", "market-public"}[index], ""},
	}
	pairs[0].examiner = otherSeat("pm-scope", "pm-spec", pairs[0].primary)
	pairs[2].examiner = otherSeat("qa-flow", "qa-gate", pairs[2].primary)
	pairs[3].examiner = otherSeat("ui-flow", "ui-visual", pairs[3].primary)
	pairs[4].examiner = otherSeat("strategy-stage", "strategy-risk", pairs[4].primary)
	pairs[5].examiner = otherSeat("market-user", "market-public", pairs[5].primary)
	out := make([]CouncilTurn, 0, 13)
	for _, pair := range pairs {
		out = append(out, CouncilTurn{pair.primary, "independent"})
	}
	for _, pair := range pairs {
		out = append(out, CouncilTurn{pair.examiner, "challenge"})
	}
	return append(out, CouncilTurn{"editor", "synthesis"})
}

func otherSeat(a, b, id string) string {
	if id == a {
		return b
	}
	return a
}

func productTeamFullTurns() []CouncilTurn {
	out := []CouncilTurn{}
	for _, member := range ProductTeamRoster() {
		out = append(out, CouncilTurn{member.ID, "independent"})
	}
	for _, pair := range [][2]string{
		{"pm-spec", "pm-scope"},
		{"qa-flow", "pm-spec"},
		{"ui-flow", "dev-web"},
		{"qa-gate", "dev-api"},
		{"strategy-risk", "dev-runtime"},
		{"dev-web", "ui-flow"},
		{"dev-api", "ui-visual"},
		{"market-public", "strategy-stage"},
		{"pm-scope", "strategy-risk"},
		{"strategy-stage", "market-user"},
		{"market-user", "market-public"},
		{"dev-runtime", "qa-flow"},
		{"ui-visual", "qa-gate"},
	} {
		out = append(out, CouncilTurn{pair[0], "challenge"})
	}
	return append(out, CouncilTurn{"editor", "synthesis"})
}

func ProductTeamExamTarget(c CouncilConfig, day, examiner string) string {
	for i, turn := range ProductTeamBaseTurns(c, day) {
		if turn.Phase != "challenge" || turn.AgentID != examiner {
			continue
		}
		if c.ProductTeamTier == "full" {
			return productTeamFullExam(examiner)
		}
		primaries := productTeamDutyTurns(ProductTeamDayIndex(day))
		return primaries[i-6].AgentID
	}
	return ""
}

func productTeamFullExam(examiner string) string {
	for _, pair := range [][2]string{
		{"pm-spec", "pm-scope"}, {"qa-flow", "pm-spec"}, {"ui-flow", "dev-web"}, {"qa-gate", "dev-api"},
		{"strategy-risk", "dev-runtime"}, {"dev-web", "ui-flow"}, {"dev-api", "ui-visual"}, {"market-public", "strategy-stage"},
		{"pm-scope", "strategy-risk"}, {"strategy-stage", "market-user"}, {"market-user", "market-public"}, {"dev-runtime", "qa-flow"}, {"ui-visual", "qa-gate"},
	} {
		if pair[0] == examiner {
			return pair[1]
		}
	}
	return ""
}

func ProductTeamSpeakers(c CouncilConfig, day string) []CouncilAgent {
	seen := map[string]bool{}
	out := []CouncilAgent{}
	for _, turn := range ProductTeamBaseTurns(c, day) {
		if seen[turn.AgentID] {
			continue
		}
		seen[turn.AgentID] = true
		out = append(out, productTeamByID(turn.AgentID))
	}
	return out
}
