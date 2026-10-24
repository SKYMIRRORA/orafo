package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func creationImportFixtureContent(t *testing.T, alias, script, first, second, board string) string {
	t.Helper()
	content, err := json.Marshal(domain.Row{
		"format": "orafo-script-v1", "text": "剧情正文保留这个编号：" + first,
		"messages": []domain.Row{{"role": "user", "text": "原消息中的编号不替换：" + first}},
		"custom":   domain.Row{"literalId": first, "pendingInstruction": "故事里的字段名，不是执行状态"},
		alias: domain.Row{
			"mode": "general", "section": "outline", "issues": []string{},
			"pendingInstruction": "不得自动调用文字模型", "paintFirst": true, "reveal": true,
			"boards": []domain.Row{{"id": board, "name": "主画布 " + first}, {"id": "canvas-secondary", "name": "第二画布"}},
			"board":  "canvas-secondary", "boardNodes": domain.Row{script: board, first: "canvas-secondary", second: "canvas-secondary"},
			"sequence":            []domain.Row{{"from": script, "to": first, "label": "保留文本 " + first}, {"from": first, "to": second}},
			"nodeSessions":        domain.Row{first: domain.Row{"messages": []domain.Row{{"role": "user", "text": first}}}},
			"conversationHeads":   domain.Row{first: domain.Row{"id": "topic-local"}},
			"conversationHistory": []domain.Row{{"id": "topic-local", "cardId": first, "title": first, "messages": []domain.Row{{"role": "user", "text": first}}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func creationAssertImportedContent(t *testing.T, content, alias, script, first, second, board string, ids map[string]string, conversations bool) {
	t.Helper()
	var envelope domain.Row
	if err := json.Unmarshal([]byte(content), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope["text"] != "剧情正文保留这个编号："+first {
		t.Fatal("narrative UUID text changed", envelope["text"])
	}
	if domain.String(domain.DecodeRow(envelope["custom"]), "literalId") != first {
		t.Fatal("arbitrary JSON identity was rewritten")
	}
	studio := domain.DecodeRow(envelope[alias])
	for _, key := range []string{"pendingInstruction", "paintFirst", "reveal"} {
		if _, found := studio[key]; found {
			t.Fatal("import retained one-shot launch intent", key)
		}
	}
	next := func(old string) string {
		if replacement := ids[old]; replacement != "" {
			return replacement
		}
		return old
	}
	boardNodes := domain.DecodeRow(studio["boardNodes"])
	if boardNodes[next(script)] != next(board) || boardNodes[next(first)] != "canvas-secondary" || boardNodes[next(second)] != "canvas-secondary" {
		t.Fatal("multi-board placement lost identities", boardNodes)
	}
	if _, found := boardNodes[first]; next(first) != first && found {
		t.Fatal("old entity key survived node remap")
	}
	if studio["board"] != "canvas-secondary" {
		t.Fatal("local selected board was replaced")
	}
	boards := studio["boards"].([]any)
	if domain.DecodeRow(boards[0])["id"] != next(board) || domain.DecodeRow(boards[0])["name"] != "主画布 "+first || domain.DecodeRow(boards[1])["id"] != "canvas-secondary" {
		t.Fatal("board IDs or name data changed", boards)
	}
	sequence := studio["sequence"].([]any)
	firstLink, secondLink := domain.DecodeRow(sequence[0]), domain.DecodeRow(sequence[1])
	if firstLink["from"] != next(script) || firstLink["to"] != next(first) || secondLink["from"] != next(first) || secondLink["to"] != next(second) || firstLink["label"] != "保留文本 "+first {
		t.Fatal("sequence endpoints or literal prose changed", sequence)
	}
	if conversations {
		messages := envelope["messages"].([]any)
		if domain.DecodeRow(messages[0])["text"] != "原消息中的编号不替换："+first {
			t.Fatal("message prose changed")
		}
		sessions := domain.DecodeRow(studio["nodeSessions"])
		if _, found := sessions[next(first)]; !found {
			t.Fatal("session node identity not remapped")
		}
		if _, found := domain.DecodeRow(studio["conversationHeads"])[next(first)]; !found {
			t.Fatal("conversation head not remapped")
		}
		topics := studio["conversationHistory"].([]any)
		if domain.DecodeRow(topics[0])["cardId"] != next(first) || domain.DecodeRow(topics[0])["title"] != first {
			t.Fatal("conversation target or plain title changed")
		}
	}
}

func TestCreationImportScriptEnvelopeRemapsOnlyKnownPositions(t *testing.T) {
	script, first, second, board := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	ids := map[string]string{script: domain.ID(), first: domain.ID(), second: domain.ID(), board: domain.ID()}
	for _, alias := range []string{"studio", "scriptStudio"} {
		t.Run(alias, func(t *testing.T) {
			original := creationImportFixtureContent(t, alias, script, first, second, board)
			mapped := creationImportScriptContent(original, ids)
			creationAssertImportedContent(t, mapped, alias, script, first, second, board, ids, true)
			if !strings.Contains(original, "pendingInstruction") {
				t.Fatal("source fixture unexpectedly mutated")
			}
		})
	}
	for _, content := range []string{"正文写着 " + first, `{"format":"another-format","text":"` + first + `","studio":{"paintFirst":true}}`, `{"format":"orafo-script-v1","text":42,"studio":{"paintFirst":true}}`, `{"format":"orafo-script-v1","text":null,"studio":{"paintFirst":true}}`, "{not-json"} {
		if got := creationImportScriptContent(content, ids); got != content {
			t.Fatal("unrecognized content was reinterpreted", got)
		}
	}
}

func TestCreationImportAndFixedCopyRetainMultiBoardGraphWithoutLaunch(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	first, second, script := createEntity(t, s, p, pr), createEntity(t, s, p, pr), domain.ID()
	content := creationImportFixtureContent(t, "studio", script, first, second, pr.BoardID)
	if _, err := s.Execute(ctx, p, envelope(p, pr, "entity.create", domain.Row{"id": script, "type": "script", "title": "多画布剧本", "content": content}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	source, err := s.Snapshot(ctx, p, pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	op := domain.ID()
	imported, err := s.ImportProject(ctx, p, op, Hash("legacy-multiboard-archive"), "导入的多画布", source, map[string]domain.Row{}, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	check := func(project domain.Project, ids map[string]string, conversations bool) {
		got, err := s.Snapshot(ctx, p, project.ID)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, row := range got.Entities {
			if row["id"] == ids[script] {
				found = true
				creationAssertImportedContent(t, domain.String(row, "content"), "studio", script, first, second, pr.BoardID, ids, conversations)
			}
		}
		if !found {
			t.Fatal("copied script missing")
		}
		var count int
		if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, project.ID).Scan(&count); err != nil || count != 0 {
			t.Fatal("import or copy dispatched a Run", count, err)
		}
	}
	check(imported.Project, imported.IDMap, true)
	replayed, err := s.ImportProject(ctx, p, op, Hash("legacy-multiboard-archive"), "导入的多画布", source, map[string]domain.Row{}, json.RawMessage(`{}`))
	if err != nil || !replayed.Replayed || replayed.Project.ID != imported.Project.ID {
		t.Fatal("import original identity not idempotent", err)
	}
	version, _, err := s.SaveCreationVersion(ctx, p, pr.ID, SaveCreationVersion{OperationID: domain.ID(), Name: "多画布固定版", BranchID: pr.BranchID, ExpectedRevision: source.Project.Revision})
	if err != nil {
		t.Fatal(err)
	}
	copied, err := s.CopyCreationVersion(ctx, p, pr.ID, version.ID, domain.ID(), "从固定版另开")
	if err != nil {
		t.Fatal(err)
	}
	check(copied.Project, copied.IDMap, false)
	// Source text and intent are evidence of what was supplied. Import does not
	// mutate the old project or consume its launch flag.
	fresh, err := s.Snapshot(ctx, p, pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fresh.Entities {
		if row["id"] == script && row["content"] != content {
			t.Fatal("source project content changed")
		}
	}
}

func TestCreationImportAndFixedCopyPreserveStructuredContent(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	first, second := createEntity(t, s, p, pr), createEntity(t, s, p, pr)
	source, err := s.Snapshot(ctx, p, pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	object := domain.Row{"content": []any{domain.Row{"text": "对象正文 " + first}, domain.Row{"text": "另一段"}}, "literalId": first}
	array := []any{domain.Row{"text": "数组段落"}, domain.Row{"content": []any{domain.Row{"text": "嵌套内容 " + second}}}}
	for _, row := range source.Entities {
		if row["id"] == first {
			row["content"] = object
		}
		if row["id"] == second {
			row["content"] = array
		}
	}
	imported, err := s.ImportProject(ctx, p, domain.ID(), Hash("structured-content-archive"), "结构化文稿导入", source, map[string]domain.Row{}, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	check := func(project domain.Project, firstID, secondID string) domain.Snapshot {
		doc, err := s.Snapshot(ctx, p, project.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, expected := range []struct {
			id   string
			body any
		}{{firstID, object}, {secondID, array}} {
			found := false
			for _, row := range doc.Entities {
				if row["id"] != expected.id {
					continue
				}
				found = true
				var actual any
				if text, ok := row["content"].(string); ok {
					if err = json.Unmarshal([]byte(text), &actual); err != nil {
						t.Fatal("structured body became empty", err)
					}
				} else {
					actual = row["content"]
				}
				if creationHash(actual) != creationHash(expected.body) {
					t.Fatal("structured body changed", row["content"])
				}
			}
			if !found {
				t.Fatal("missing structured body", expected.id)
			}
		}
		return doc
	}
	firstID, secondID := imported.IDMap[first], imported.IDMap[second]
	doc := check(imported.Project, firstID, secondID)
	fixed, _, err := s.SaveCreationVersion(ctx, p, imported.Project.ID, SaveCreationVersion{OperationID: domain.ID(), Name: "结构化固定版", BranchID: imported.Project.BranchID, ExpectedRevision: doc.Project.Revision})
	if err != nil {
		t.Fatal(err)
	}
	copied, err := s.CopyCreationVersion(ctx, p, imported.Project.ID, fixed.ID, domain.ID(), "结构化固定版另开")
	if err != nil {
		t.Fatal(err)
	}
	check(copied.Project, copied.IDMap[firstID], copied.IDMap[secondID])
}
