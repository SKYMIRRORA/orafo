package domain

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// TeamRef identifies a saved project object. Assets use revision 1 and their
// immutable SHA256; no private Run payload or conversation is a submission.
type TeamRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	SHA256   string `json:"sha256,omitempty"`
}
type TeamSubmissionInput struct {
	Refs []TeamRef `json:"refs"`
	Note string    `json:"note,omitempty"`
}
type TeamExecutionRef struct {
	PlanID     string `json:"planId"`
	TaskID     string `json:"taskId"`
	Generation int    `json:"generation"`
}
type TeamExecutionSummary struct {
	TeamExecutionRef
	TargetObjectID string `json:"-"`
	ActorID        string `json:"actorId"`
	Profile        string `json:"profile"`
	Role           string `json:"role"`
	Name           string `json:"name"`
	State          string `json:"state"`
	RunID          string `json:"runId,omitempty"`
	Available      bool   `json:"available"`
}
type TeamCommand struct {
	CommandID        string               `json:"commandId"`
	BranchID         string               `json:"branchId"`
	Action           string               `json:"action"`
	ItemID           string               `json:"itemId,omitempty"`
	ExpectedRevision int64                `json:"expectedRevision"`
	Title            string               `json:"title,omitempty"`
	Goal             string               `json:"goal,omitempty"`
	AssigneeID       string               `json:"assigneeId,omitempty"`
	ReviewerIDs      []string             `json:"reviewerIds,omitempty"`
	Targets          []TeamRef            `json:"targets,omitempty"`
	Protected        []TeamRef            `json:"protected,omitempty"`
	DueDate          string               `json:"dueDate,omitempty"`
	DependsOn        []string             `json:"dependsOn,omitempty"`
	Completion       string               `json:"completion,omitempty"`
	Submission       *TeamSubmissionInput `json:"submission,omitempty"`
	Decision         string               `json:"decision,omitempty"`
	Note             string               `json:"note,omitempty"`
	Execution        *TeamExecutionRef    `json:"execution,omitempty"`
}
type TeamMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}
type TeamDecision struct {
	ReviewerID string `json:"reviewerId"`
	Decision   string `json:"decision"`
}
type TeamSubmission struct {
	ID           string         `json:"id"`
	SubmittedBy  string         `json:"submittedBy"`
	Refs         []TeamRef      `json:"refs"`
	Note         string         `json:"note"`
	RoundID      string         `json:"roundId"`
	ReviewStatus string         `json:"reviewStatus"`
	Decisions    []TeamDecision `json:"decisions"`
	Current      bool           `json:"current"`
	Used         bool           `json:"used"`
	UsageIDs     []string       `json:"usageIds"`
}
type TeamItem struct {
	ID            string                 `json:"id"`
	Revision      int64                  `json:"revision"`
	Cycle         int64                  `json:"cycle"`
	Title         string                 `json:"title"`
	Goal          string                 `json:"goal"`
	CreatedBy     string                 `json:"createdBy"`
	AssigneeID    string                 `json:"assigneeId"`
	ReviewerIDs   []string               `json:"reviewerIds"`
	Targets       []TeamRef              `json:"targets"`
	Protected     []TeamRef              `json:"protected"`
	DependsOn     []string               `json:"dependsOn"`
	DueDate       string                 `json:"dueDate"`
	Completion    string                 `json:"completion"`
	Acceptance    string                 `json:"acceptance"`
	State         string                 `json:"state"`
	BlockedReason string                 `json:"blockedReason,omitempty"`
	Cancelled     bool                   `json:"cancelled"`
	Submission    *TeamSubmission        `json:"submission,omitempty"`
	Executions    []TeamExecutionSummary `json:"executions"`
}
type TeamCoverage struct {
	Limit     int  `json:"limit"`
	Returned  int  `json:"returned"`
	Truncated bool `json:"truncated"`
}
type TeamSnapshot struct {
	ProjectID       string       `json:"projectId"`
	BranchID        string       `json:"branchId"`
	Items           []TeamItem   `json:"items"`
	Members         []TeamMember `json:"members"`
	Coverage        TeamCoverage `json:"coverage"`
	SharingBoundary string       `json:"sharingBoundary"`
}
type TeamReceipt struct {
	CommandID        string   `json:"commandId"`
	ProjectID        string   `json:"projectId"`
	BranchID         string   `json:"branchId"`
	Action           string   `json:"action"`
	ActorID          string   `json:"actorId"`
	WorkspaceID      string   `json:"workspaceId"`
	RequestHash      string   `json:"requestHash"`
	ExpectedRevision int64    `json:"expectedRevision"`
	Item             TeamItem `json:"item"`
	EventID          int64    `json:"eventId"`
	Replayed         bool     `json:"replayed"`
}

func (c TeamCommand) Validate() error {
	if !ValidID(c.CommandID) || !ValidID(c.BranchID) || c.ExpectedRevision < 0 || c.ExpectedRevision > 9007199254740991 {
		return E("invalid_argument", "事项命令身份、分支或版本无效")
	}
	switch c.Action {
	case "create":
		if c.ExpectedRevision != 0 {
			return E("invalid_argument", "新事项的版本必须为零")
		}
	case "accept", "decline", "reassign", "submit", "decide", "cancel", "bindExecution":
		if !ValidID(c.ItemID) || c.ExpectedRevision < 1 {
			return E("invalid_argument", "请明确事项及当前版本")
		}
	default:
		return E("invalid_argument", "未知协作事项动作")
	}
	if c.ItemID != "" && !ValidID(c.ItemID) || c.AssigneeID != "" && !ValidID(c.AssigneeID) || len(c.ReviewerIDs) > 20 || len(c.DependsOn) > 30 || len(c.Targets) > 30 || len(c.Protected) > 30 {
		return E("invalid_argument", "事项成员或引用范围无效")
	}
	for _, ids := range [][]string{c.ReviewerIDs, c.DependsOn} {
		seen := map[string]bool{}
		for _, id := range ids {
			if !ValidID(id) || seen[id] {
				return E("invalid_argument", "事项身份无效或重复")
			}
			seen[id] = true
		}
	}
	for _, value := range []struct {
		s   string
		max int
	}{{c.Title, 200}, {c.Goal, 2000}, {c.Note, 500}} {
		if !utf8.ValidString(value.s) || strings.ContainsRune(value.s, 0) || utf8.RuneCountInString(value.s) > value.max {
			return E("invalid_argument", "事项文字过长或含非法字符")
		}
	}
	if c.DueDate != "" {
		if e := ValidateProjectDueDate(c.DueDate); e != nil {
			return e
		}
	}
	if c.Completion != "" && c.Completion != "reviewed" && c.Completion != "used" {
		return E("invalid_argument", "事项完成方式无效")
	}
	refs := append(append([]TeamRef{}, c.Targets...), c.Protected...)
	if c.Submission != nil {
		if len(c.Submission.Refs) < 1 || len(c.Submission.Refs) > 30 || !utf8.ValidString(c.Submission.Note) || strings.ContainsRune(c.Submission.Note, 0) || utf8.RuneCountInString(c.Submission.Note) > 1000 {
			return E("invalid_argument", "请提交有限范围的固定成果")
		}
		refs = append(refs, c.Submission.Refs...)
	}
	for _, r := range refs {
		if !ValidID(r.ID) || r.Revision < 1 || r.Revision > 9007199254740991 {
			return E("invalid_argument", "成果身份与固定版本无效")
		}
		switch r.Kind {
		case "entity", "scriptDocument", "take", "asset", "clip":
		default:
			return E("invalid_argument", "此类对象尚未接通团队提交")
		}
	}
	if c.Execution != nil && (c.Execution.PlanID == "" || c.Execution.TaskID == "" || c.Execution.Generation < 1) {
		return E("invalid_argument", "请明确原执行计划、任务及代次")
	}
	allowed := map[string]bool{"commandId": true, "branchId": true, "action": true, "itemId": true, "expectedRevision": true}
	fields := map[string][]string{
		"create": {"title", "goal", "assigneeId", "reviewerIds", "targets", "protected", "dueDate", "dependsOn", "completion"},
		"accept": {}, "decline": {"note"}, "reassign": {"assigneeId", "reviewerIds", "targets", "protected", "note"},
		"submit": {"submission"}, "decide": {"decision", "note"}, "cancel": {"note"}, "bindExecution": {"execution"},
	}
	for _, key := range fields[c.Action] {
		allowed[key] = true
	}
	raw, _ := json.Marshal(c)
	var present map[string]any
	_ = json.Unmarshal(raw, &present)
	for key := range present {
		if !allowed[key] {
			return E("invalid_argument", "此事项动作不接受字段 "+key)
		}
	}
	return nil
}
