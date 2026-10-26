package harness

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

type personalContextObjectPin struct {
	Revision      int64
	MessageIndex  int
	PreviewOnly   bool
	LegacyPreview *string
}

const personalContextObjectSourcePrefix = "personal.context.object:"
const personalContextHistoryChecked = "personal.context.history.checked"

func mergePersonalContextObjectPins(dst, incoming map[string]personalContextObjectPin) error {
	for id, pin := range incoming {
		if !personalID(id) || pin.Revision < 1 || len(dst) >= 256 && dst[id].Revision == 0 {
			return personalContextReceiptInvalid()
		}
		if old, exists := dst[id]; exists && old.Revision != pin.Revision {
			return personalError("PERSONAL_CONTEXT_SOURCE_CHANGED", "同一对象的原来源版本冲突，未混合直读与历史答案")
		}
		if pin.LegacyPreview == nil {
			pin.LegacyPreview = dst[id].LegacyPreview
		}
		dst[id] = pin
	}
	return nil
}

func personalContextObjectRevisions(pins map[string]personalContextObjectPin) map[string]int64 {
	values := map[string]int64{}
	for id, pin := range pins {
		values[id] = pin.Revision
	}
	return values
}

func appendPersonalContextObjectSources(render *PromptRender, index int, pins map[string]personalContextObjectPin, checked bool) {
	ids := make([]string, 0, len(pins))
	for id := range pins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		render.Sources = append(render.Sources, SourceMap{MessageIndex: index, Source: personalContextObjectSourcePrefix + id, Revision: pins[id].Revision})
	}
	if checked {
		render.Sources = append(render.Sources, SourceMap{MessageIndex: index, Source: personalContextHistoryChecked, Revision: 1, Variable: imageHash(marshal(personalContextObjectRevisions(pins)))})
	}
}

// The existing render hash covers these source maps. A checked empty manifest
// means no object dependency was found in the original attempts; absence of a
// manifest on an inherited assistant answer is never that proof.
func personalContextRenderObjectPins(run Run, render PromptRender) (map[string]personalContextObjectPin, error) {
	pins, err := personalContextObjectPins(run, render.Messages)
	if err != nil {
		return nil, err
	}
	byMessage := map[int]map[string]personalContextObjectPin{}
	checked := map[int]string{}
	for _, source := range render.Sources {
		if source.Source != personalContextHistoryChecked && !strings.HasPrefix(source.Source, personalContextObjectSourcePrefix) {
			continue
		}
		if source.MessageIndex < 0 || source.MessageIndex >= len(render.Messages) || render.Messages[source.MessageIndex].Role != "assistant" && render.Messages[source.MessageIndex].Role != "tool" {
			return nil, personalContextReceiptInvalid()
		}
		if source.Source == personalContextHistoryChecked {
			if source.Revision != 1 || render.Messages[source.MessageIndex].Role != "assistant" || len(render.Messages[source.MessageIndex].ToolCalls) != 0 || source.Variable == "" {
				return nil, personalContextReceiptInvalid()
			}
			checked[source.MessageIndex] = source.Variable
			continue
		}
		id := strings.TrimPrefix(source.Source, personalContextObjectSourcePrefix)
		if byMessage[source.MessageIndex] == nil {
			byMessage[source.MessageIndex] = map[string]personalContextObjectPin{}
		}
		if err = mergePersonalContextObjectPins(byMessage[source.MessageIndex], map[string]personalContextObjectPin{id: {Revision: source.Revision, MessageIndex: source.MessageIndex, PreviewOnly: true}}); err != nil {
			return nil, err
		}
	}
	for index, message := range render.Messages {
		if message.Role == "assistant" && len(message.ToolCalls) == 0 && checked[index] != imageHash(marshal(personalContextObjectRevisions(byMessage[index]))) {
			return nil, personalError("PERSONAL_CONTEXT_UNPROVABLE", "历史助手答复缺少原对象来源清单，未把空来源当安全")
		}
	}
	for index := range render.Messages {
		values := byMessage[index]
		if err = mergePersonalContextObjectPins(pins, values); err != nil {
			return nil, err
		}
	}
	return pins, nil
}

func personalContextReceiptInvalid() error {
	return personalError("PERSONAL_CONTEXT_RECEIPT_INVALID", "对象读取的原调用、范围或Unicode覆盖回执不一致，未把摘要当全文")
}

// Only a registered assistant tool request followed by its matching original
// tool reply can supply read evidence. Prose mentioning an ID or a revision is
// never a source pin. The returned pins retain preview/full-page distinctions.
func personalContextObjectPins(run Run, messages []gateway.Message) (map[string]personalContextObjectPin, error) {
	pins := map[string]personalContextObjectPin{}
	if run.PersonalAgent == nil {
		return pins, nil
	}
	calls := map[string]gateway.ToolCall{}
	seen := map[string]string{}
	for index, m := range messages {
		if m.Role == "assistant" {
			for _, call := range m.ToolCalls {
				if call.Function.Name != "current_object_read" && call.Function.Name != "current_objects_list" && call.Function.Name != "current_project_read" && call.Function.Name != "conversation_history_read" {
					continue
				}
				if call.ID == "" || call.Type != "function" || !run.Scope.AllowsTool(call.Function.Name) {
					return nil, personalContextReceiptInvalid()
				}
				if old, exists := calls[call.ID]; exists && string(marshal(old)) != string(marshal(call)) {
					return nil, personalContextReceiptInvalid()
				}
				calls[call.ID] = call
			}
			continue
		}
		if m.Role != "tool" {
			continue
		}
		call, paired := calls[m.ToolCallID]
		if !paired {
			continue
		}
		if original, exists := seen[m.ToolCallID]; exists {
			if original != m.Content {
				return nil, personalContextReceiptInvalid()
			}
			continue
		}
		seen[m.ToolCallID] = m.Content
		if call.Function.Name == "conversation_history_read" {
			var history struct {
				Kind           string           `json:"kind"`
				ConversationID string           `json:"conversationId"`
				CurrentRunID   string           `json:"currentRunId"`
				Outcome        string           `json:"outcome"`
				Denied         bool             `json:"denied"`
				Empty          bool             `json:"empty"`
				ObjectSources  map[string]int64 `json:"objectSources"`
				Entry          struct {
					Role string `json:"role"`
				} `json:"entry"`
			}
			if json.Unmarshal([]byte(m.Content), &history) != nil {
				return nil, personalContextReceiptInvalid()
			}
			if history.Outcome == "denied" || history.Denied {
				continue
			}
			if history.Kind != personalHistoryToolKind || history.ConversationID != run.PersonalAgent.ConversationID || history.CurrentRunID != run.ID || !history.Empty && history.Entry.Role != "user" && history.Entry.Role != "assistant" || history.Entry.Role == "assistant" && history.ObjectSources == nil {
				return nil, personalContextReceiptInvalid()
			}
			values := map[string]personalContextObjectPin{}
			for id, revision := range history.ObjectSources {
				values[id] = personalContextObjectPin{Revision: revision, MessageIndex: index, PreviewOnly: true}
			}
			if err := mergePersonalContextObjectPins(pins, values); err != nil {
				return nil, err
			}
			continue
		}
		var value struct {
			Kind      string `json:"contextReadKind"`
			ProjectID string `json:"projectId"`
			BranchID  string `json:"branchId"`
			ObjectID  string `json:"objectId"`
			Revision  int64  `json:"revision"`
			Denied    bool   `json:"denied"`
			Status    string `json:"status"`
			Outcome   string `json:"outcome"`
			Error     any    `json:"error"`
			Items     []struct {
				ID       string `json:"id"`
				Revision int64  `json:"revision"`
			} `json:"items"`
			Cards []struct {
				ID       string  `json:"id"`
				Revision int64   `json:"revision"`
				Text     *string `json:"text"`
			} `json:"cards"`
			Content struct {
				Text      string `json:"text"`
				Offset    int    `json:"offset"`
				Limit     int    `json:"limit"`
				Total     int    `json:"totalCharacters"`
				Unit      string `json:"unit"`
				Complete  bool   `json:"complete"`
				Truncated bool   `json:"truncated"`
				Before    int    `json:"omittedBeforeCharacters"`
				After     int    `json:"omittedAfterCharacters"`
				Range     struct {
					Start int `json:"start"`
					End   int `json:"end"`
				} `json:"readRange"`
			} `json:"content"`
		}
		if json.Unmarshal([]byte(m.Content), &value) != nil {
			return nil, personalContextReceiptInvalid()
		}
		// Explicit tool denials contain no read fact. Legacy overview receipts
		// predate this marker but still need their original scoped preview pins.
		if value.Denied || value.Error != nil || value.Status == "denied" || value.Outcome == "denied" {
			continue
		}
		legacyPreview := value.Kind == "" && run.PersonalAgent.LoopPolicyVersion == 0 && call.Function.Name == "current_project_read"
		b := run.PersonalAgent
		if (!legacyPreview && value.Kind != call.Function.Name) || value.ProjectID != b.ProjectID || value.BranchID != b.BranchID || b.ProjectID == "" || b.BranchID == "" {
			return nil, personalContextReceiptInvalid()
		}
		add := func(id string, revision int64, preview bool) error {
			if !personalID(id) || revision < 1 {
				return personalContextReceiptInvalid()
			}
			if old, exists := pins[id]; exists && old.Revision != revision {
				return personalError("PERSONAL_CONTEXT_SOURCE_CHANGED", "本轮读到同一对象的不同版本，未把它们拼成一份来源")
			}
			old := pins[id]
			pins[id] = personalContextObjectPin{Revision: revision, MessageIndex: index, PreviewOnly: preview, LegacyPreview: old.LegacyPreview}
			return nil
		}
		switch call.Function.Name {
		case "current_object_read":
			var args struct {
				ObjectID         string `json:"objectId"`
				ExpectedRevision int64  `json:"expectedRevision"`
				Offset           int    `json:"offset"`
				Limit            int    `json:"limit"`
			}
			if canvasDecodeArgs(call.Function.Arguments, &args, "objectId", "expectedRevision", "offset", "limit") != nil || !canvasTextBounds(args.Offset, args.Limit) || args.ObjectID != value.ObjectID || args.ExpectedRevision != value.Revision {
				return nil, personalContextReceiptInvalid()
			}
			c := value.Content
			start := min(args.Offset, c.Total)
			end := start + utf8.RuneCountInString(c.Text)
			if c.Total < 0 || c.Unit != "unicode_characters" || c.Offset != args.Offset || c.Limit != args.Limit || end > c.Total || end-start > args.Limit || c.Range.Start != start || c.Range.End != end || c.Before != start || c.After != c.Total-end || c.Complete != (args.Offset == 0 && end == c.Total) || c.Truncated != (end < c.Total) {
				return nil, personalContextReceiptInvalid()
			}
			if err := add(value.ObjectID, value.Revision, !c.Complete); err != nil {
				return nil, err
			}
		case "current_objects_list":
			if _, err := canvasPageArgs(call.Function.Arguments, "canvas.objects.list"); err != nil {
				return nil, personalContextReceiptInvalid()
			}
			for _, item := range value.Items {
				if err := add(item.ID, item.Revision, true); err != nil {
					return nil, err
				}
			}
		case "current_project_read":
			var args struct {
				AssetOffset int `json:"assetOffset"`
			}
			if canvasDecodeArgs(call.Function.Arguments, &args) != nil || args.AssetOffset < 0 || args.AssetOffset > 10000 || value.Cards == nil {
				return nil, personalContextReceiptInvalid()
			}
			for _, item := range value.Cards {
				if err := add(item.ID, item.Revision, true); err != nil {
					return nil, err
				}
				if legacyPreview && item.Text != nil {
					pin := pins[item.ID]
					if pin.LegacyPreview != nil && *pin.LegacyPreview != *item.Text {
						return nil, personalContextReceiptInvalid()
					}
					pin.LegacyPreview = item.Text
					pins[item.ID] = pin
				}
			}
		}
	}
	for id := range calls {
		if _, received := seen[id]; !received {
			return nil, personalContextReceiptInvalid()
		}
	}
	return pins, nil
}

// Call after project/member and memory locks, before inspection child/parent
// Run locks. These original entity rows stay locked through local dispatch
// admission. This does not manufacture a provider-send receipt.
func (r *Repository) lockPersonalContextObjectSourcesTx(ctx context.Context, tx pgx.Tx, run Run, messages []gateway.Message, sources ...[]SourceMap) error {
	render := PromptRender{Messages: messages}
	for _, value := range sources {
		render.Sources = append(render.Sources, value...)
	}
	pins, err := personalContextRenderObjectPins(run, render)
	if err != nil || len(pins) == 0 {
		return err
	}
	return r.lockPersonalContextObjectPinsTx(ctx, tx, run, pins)
}

func (r *Repository) lockPersonalContextObjectPinsTx(ctx context.Context, tx pgx.Tx, run Run, pins map[string]personalContextObjectPin) error {
	var err error
	ids := make([]string, 0, len(pins))
	for id := range pins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	b := run.PersonalAgent
	for _, id := range ids {
		var revision int64
		var safePreview string
		err = tx.QueryRow(ctx, `SELECT e.revision,left(cc.text,500) FROM creative_entities e `+canvasEntityContentJoinSQL+` WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4 FOR SHARE OF e`, id, run.Scope.WorkspaceID, b.ProjectID, b.BranchID).Scan(&revision, &safePreview)
		if errors.Is(err, pgx.ErrNoRows) {
			return personalError("PERSONAL_CONTEXT_SOURCE_CHANGED", "本轮已读取的原对象已删除或不再属于原工程分支，未继续派发")
		}
		if err != nil {
			return err
		}
		if revision != pins[id].Revision {
			return personalError("PERSONAL_CONTEXT_SOURCE_CHANGED", "本轮已读取的对象已换版，原回执保留；未继续发送混合版本来源")
		}
		if preview := pins[id].LegacyPreview; preview != nil && *preview != safePreview {
			return personalError("PERSONAL_CONTEXT_RECEIPT_INVALID", "旧概览不符合安全正文投影，原身份与回执保留；未重发嵌入会话或界面资料")
		}
	}
	return nil
}

// Aggregate only this old Run's saved attempts. Ancestor dependencies were
// already frozen in their original render; this never recursively loads Runs.
func (r *Repository) personalRunObjectSources(ctx context.Context, old Run) (map[string]personalContextObjectPin, bool, error) {
	rows, err := r.Pool.Query(ctx, `SELECT render,result FROM runtime_attempts WHERE run_id=$1 AND status='succeeded' ORDER BY step`, old.ID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	pins, found := map[string]personalContextObjectPin{}, false
	for rows.Next() {
		found = true
		var raw, result []byte
		if err = rows.Scan(&raw, &result); err != nil {
			return nil, false, err
		}
		var render PromptRender
		var out gateway.Result
		if json.Unmarshal(raw, &render) != nil || json.Unmarshal(result, &out) != nil || render.Compiler != "orafo-personal-agent-v1" || render.Hash == "" || render.PayloadDeleted {
			return nil, false, personalContextReceiptInvalid()
		}
		copy := render
		RefreshRenderHash(&copy)
		if copy.Hash != render.Hash {
			return nil, false, personalContextReceiptInvalid()
		}
		values, e := personalContextRenderObjectPins(old, render)
		if e != nil {
			return nil, false, e
		}
		if e = mergePersonalContextObjectPins(pins, values); e != nil {
			return nil, false, e
		}
		messages := append([]gateway.Message{{Role: "assistant", ToolCalls: out.ToolCalls}}, out.ToolMessages...)
		values, e = personalContextObjectPins(old, messages)
		if e != nil {
			return nil, false, e
		}
		if e = mergePersonalContextObjectPins(pins, values); e != nil {
			return nil, false, e
		}
	}
	return pins, found, rows.Err()
}

func (r *Repository) personalHistoryObjectSources(ctx context.Context, current, old Run) (map[string]personalContextObjectPin, bool, error) {
	pins, found, err := r.personalRunObjectSources(ctx, old)
	if err != nil {
		var re *RuntimeError
		if errors.As(err, &re) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	if len(pins) == 0 {
		return pins, true, nil
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)
	scope := current.Scope
	scope.ProjectID, scope.BranchID = current.PersonalAgent.ProjectID, current.PersonalAgent.BranchID
	if err = productionAuthority(ctx, tx, scope, scope.ActorID, false); err == nil {
		err = r.lockPersonalContextObjectPinsTx(ctx, tx, current, pins)
	}
	if err != nil {
		var re *RuntimeError
		if errors.As(err, &re) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return pins, true, tx.Commit(ctx)
}
