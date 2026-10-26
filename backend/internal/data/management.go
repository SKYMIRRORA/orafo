package data

import (
	"orafo/internal/domain"
	"strings"
)

func (x *commandTx) manageProject() error {
	r, e := payload(x.c, "name", "description", "tags", "archived")
	if e != nil {
		return e
	}
	b, e := x.load("project", x.c.ProjectID, true)
	if e != nil {
		return e
	}
	patch := domain.Row{}
	if x.c.Type == "project.archive" {
		archived, ok := r["archived"].(bool)
		if !ok || len(r) != 1 {
			return domain.E("invalid_argument", "project.archive 只接受 archived 布尔值")
		}
		patch["status"] = "active"
		if archived {
			patch["status"] = "archived"
		}
	} else {
		if _, ok := r["archived"]; ok {
			return domain.E("invalid_argument", "请使用 project.archive 归档")
		}
		for k, v := range r {
			switch k {
			case "name":
				name, ok := v.(string)
				if !ok || strings.TrimSpace(name) == "" || len(name) > 300 {
					return domain.E("invalid_argument", "项目名需要 1–300 字节")
				}
				patch[k] = strings.TrimSpace(name)
			case "description":
				s, ok := v.(string)
				if !ok || len(s) > 10000 {
					return domain.E("invalid_argument", "项目说明过长")
				}
				patch[k] = s
			case "tags":
				aa, ok := v.([]any)
				if !ok || len(aa) > 30 {
					return domain.E("invalid_argument", "标签最多 30 个")
				}
				tags := []string{}
				seen := map[string]bool{}
				for _, a := range aa {
					tag, ok := a.(string)
					if !ok || len(tag) > 80 || strings.TrimSpace(tag) == "" {
						return domain.E("invalid_argument", "标签无效")
					}
					if !seen[tag] {
						tags = append(tags, tag)
						seen[tag] = true
					}
				}
				patch[k] = tags
			}
		}
	}
	return x.update("project", b, patch)
}
func (x *commandTx) reviewDecision() error {
	r, e := payload(x.c, "roundId", "decision", "note")
	if e != nil {
		return e
	}
	round, e := x.load("review", domain.String(r, "roundId"), true)
	if e != nil {
		return e
	}
	if domain.String(round, "purpose") == "assignment" && !x.teamReviewWrite {
		return domain.E("team_review_required", "局部事项审核请从原事项提交进入，核对当前分配和固定成果")
	}
	decision := domain.String(r, "decision")
	if decision != "approved" && decision != "changes_requested" {
		return domain.E("invalid_argument", "审核决定需为 approved 或 changes_requested")
	}
	var assigned bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM reviewer_requirements WHERE round_id=$1 AND reviewer_id=$2)`, round["id"], x.p.UserID).Scan(&assigned); e != nil {
		return e
	}
	if !assigned {
		return domain.E("forbidden", "当前身份不是本轮指定审核人")
	}
	note, ok := r["note"].(string)
	if _, present := r["note"]; present && (!ok || len([]rune(note)) > 500) {
		return domain.E("invalid_argument", "审核说明最多 500 字")
	}
	if strings.TrimSpace(note) != "" {
		if e = x.insert("comment", domain.Row{"round_id": round["id"], "reviewed_revision": round["reviewed_revision"], "author_id": x.p.UserID, "text": strings.TrimSpace(note), "anchor": domain.Row{"kind": "review-decision-note"}}); e != nil {
			return e
		}
	}
	if e = x.insert("reviewDecision", domain.Row{"round_id": round["id"], "reviewer_id": x.p.UserID, "decision": decision, "reviewed_revision": round["reviewed_revision"]}); e != nil {
		return e
	}
	var missing, changes int
	if e = x.tx.QueryRow(x.ctx, `SELECT count(*) FILTER(WHERE d.id IS NULL),count(*) FILTER(WHERE d.decision='changes_requested') FROM reviewer_requirements q LEFT JOIN review_decisions d ON d.round_id=q.round_id AND d.reviewer_id=q.reviewer_id WHERE q.round_id=$1 AND q.required`, round["id"]).Scan(&missing, &changes); e != nil {
		return e
	}
	status := "open"
	if changes > 0 {
		status = "changes_requested"
	} else if missing == 0 {
		status = "approved"
	}
	return x.update("review", round, domain.Row{"status": status})
}
