package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const PersonalAgentMaxBytes = 128 * 1024

// PersonalAgentState holds user-authored preferences and task receipts. It never
// grants authority to execute a task or changes the shared project memory store.
type PersonalAgentState struct {
	Revision int64                 `json:"revision"`
	Profile  PersonalAgentProfile  `json:"profile"`
	Memories []PersonalAgentMemory `json:"memories"`
	Tasks    []PersonalAgentTask   `json:"tasks"`
}

type PersonalAgentProfile struct {
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
}

type PersonalAgentMemory struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

type PersonalAgentTask struct {
	ID           string   `json:"id"`
	Instruction  string   `json:"instruction"`
	ProjectID    string   `json:"projectId,omitempty"`
	ProjectTitle string   `json:"projectTitle,omitempty"`
	State        string   `json:"state"`
	RunIDs       []string `json:"runIds"`
	Receipts     []string `json:"receipts"`
	Reply        string   `json:"reply"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
}

func DefaultPersonalAgent() PersonalAgentState {
	return PersonalAgentState{Profile: PersonalAgentProfile{Name: "小拍"}, Memories: []PersonalAgentMemory{}, Tasks: []PersonalAgentTask{}}
}

func personalAgentText(s string, max int, required bool) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, '\x00') && utf8.RuneCountInString(s) <= max && (!required || strings.TrimSpace(s) != "")
}

func personalAgentID(s string) bool {
	id, e := uuid.Parse(s)
	return e == nil && id != uuid.Nil && id.String() == s
}

func personalAgentTime(s string) (time.Time, bool) {
	t, e := time.Parse(time.RFC3339Nano, s)
	return t, e == nil && len(s) <= 40 && t.Year() >= 1970
}

// ValidatePersonalAgent keeps the whole document bounded and rejects malformed
// task metadata instead of silently truncating a user's explicit memories.
func ValidatePersonalAgent(in PersonalAgentState) error {
	invalid := func() error {
		return domain.E("invalid_argument", "个人智能体资料格式无效或超出长度限制")
	}
	if in.Revision < 0 || in.Revision >= 9007199254740991 || !personalAgentText(in.Profile.Name, 40, true) || !personalAgentText(in.Profile.Instructions, 2000, false) || in.Memories == nil || in.Tasks == nil || len(in.Memories) > 32 || len(in.Tasks) > 24 {
		return invalid()
	}
	memories := map[string]bool{}
	for _, m := range in.Memories {
		_, validTime := personalAgentTime(m.CreatedAt)
		if !personalAgentID(m.ID) || memories[m.ID] || !personalAgentText(m.Text, 500, true) || !validTime {
			return invalid()
		}
		memories[m.ID] = true
	}
	tasks := map[string]bool{}
	for _, task := range in.Tasks {
		created, validCreated := personalAgentTime(task.CreatedAt)
		updated, validUpdated := personalAgentTime(task.UpdatedAt)
		if !personalAgentID(task.ID) || tasks[task.ID] || !personalAgentText(task.Instruction, 4000, true) || !personalAgentText(task.Reply, 4000, false) || !personalAgentText(task.ProjectTitle, 200, false) || (task.ProjectID != "" && !personalAgentID(task.ProjectID)) || !validCreated || !validUpdated || updated.Before(created) || task.RunIDs == nil || task.Receipts == nil || len(task.RunIDs) > 12 || len(task.Receipts) > 12 {
			return invalid()
		}
		switch task.State {
		case "running", "needs_attention", "completed", "stopped", "unknown":
		default:
			return invalid()
		}
		runs := map[string]bool{}
		for _, id := range task.RunIDs {
			if !personalAgentID(id) || runs[id] {
				return invalid()
			}
			runs[id] = true
		}
		for _, receipt := range task.Receipts {
			if !personalAgentText(receipt, 500, true) {
				return invalid()
			}
		}
		tasks[task.ID] = true
	}
	raw, e := json.Marshal(in)
	if e != nil || len(raw) > PersonalAgentMaxBytes {
		return invalid()
	}
	return nil
}

// PersonalAgent is scoped to both the authenticated person and workspace.
// Viewer/reviewer members can keep their own preferences without project writes.
func (s *Store) PersonalAgent(ctx context.Context, p Principal) (PersonalAgentState, error) {
	out := DefaultPersonalAgent()
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT COALESCE(a.revision,0),a.state FROM memberships m LEFT JOIN personal_agents a ON a.workspace_id=m.workspace_id AND a.user_id=m.user_id WHERE m.workspace_id=$1 AND m.user_id=$2 AND m.disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&out.Revision, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("forbidden", "当前成员已被停用")
	}
	if e != nil {
		return out, e
	}
	revision := out.Revision
	if raw != nil {
		e = json.Unmarshal(raw, &out)
	}
	if e != nil {
		return out, e
	}
	out.Revision = revision
	profile, e := s.PersonalProfile(ctx, p)
	if e != nil {
		return out, e
	}
	out.Profile = PersonalAgentProfile{Name: profile.Name, Instructions: profile.Instructions}
	memories, e := s.PersonalMemories(ctx, p, "", false, true)
	if e != nil {
		return out, e
	}
	out.Memories = []PersonalAgentMemory{}
	for _, m := range memories {
		out.Memories = append(out.Memories, PersonalAgentMemory{ID: m.ID, Text: m.Text, CreatedAt: m.CreatedAt})
	}
	return out, nil
}

func (s *Store) SavePersonalAgent(ctx context.Context, p Principal, in PersonalAgentState) (PersonalAgentState, error) {
	return PersonalAgentState{}, domain.E("forbidden", "旧个人智能体接口现为只读，请使用个人资料和记忆接口；运行状态由服务端维护")
}
