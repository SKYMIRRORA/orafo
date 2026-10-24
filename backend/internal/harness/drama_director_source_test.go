package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type directorSourceTrapTransport struct{ calls *atomic.Int32 }

func (t directorSourceTrapTransport) RoundTrip(*http.Request) (*http.Response, error) {
	t.calls.Add(1)
	return nil, errors.New("director source test must never dispatch")
}

func directorSourceTestEntity(t *testing.T, s *data.Store, p data.Principal, project domain.Project, entityType string, blocks []domain.ScriptBlock, scenes []domain.ScriptScene) (string, string, int64) {
	t.Helper()
	ctx := context.Background()
	target, docID := uuid.NewString(), uuid.NewString()
	execute := func(kind string, body domain.Row, scope []string, revisions map[string]int64) {
		t.Helper()
		_, err := s.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: scope}, ExpectedRevisions: revisions, Payload: marshal(body)})
		if err != nil {
			t.Fatal(kind, err)
		}
	}
	execute("entity.create", domain.Row{"id": target, "type": entityType, "title": "导演来源核对", "content": "她将信封推到来客面前。"}, nil, nil)
	if blocks != nil {
		execute("script.initialize", domain.Row{"id": docID, "entityId": target, "blocks": blocks, "scenes": scenes}, []string{target}, map[string]int64{target: 1})
	}
	var revision int64
	if err := s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, target).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	return target, docID, revision
}

func directorSourceTestBlocks() ([]domain.ScriptBlock, []domain.ScriptScene) {
	scene, heading, action := uuid.NewString(), uuid.NewString(), uuid.NewString()
	return []domain.ScriptBlock{{ID: heading, Kind: "scene", Text: "内景·书房·日", SceneID: scene, ContentRevision: 1}, {ID: action, Kind: "action", Text: "她将信封推到来客面前。", SceneID: scene, ContentRevision: 1}}, []domain.ScriptScene{{ID: scene, HeadingBlockID: heading, Number: "01"}}
}

func directorSourceTestCounts(t *testing.T, a *Activities) [3]int {
	t.Helper()
	var counts [3]int
	if err := a.Repo.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM drama_agent_prepares)`).Scan(&counts[0], &counts[1], &counts[2]); err != nil {
		t.Fatal(err)
	}
	return counts
}

func TestDramaDirectorSourcePGRejectsBeforePrepareAndProvider(t *testing.T) {
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "director-source-never-sent", APIKey: "local-trap", AllowHTTP: true}, Client: &http.Client{Transport: directorSourceTrapTransport{calls: &calls}}}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"raw entity", "non-script historical document", "no scene", "heading only", "unassigned body"} {
		t.Run(name, func(t *testing.T) {
			blocks, scenes := directorSourceTestBlocks()
			if name == "raw entity" {
				blocks, scenes = nil, nil
			}
			if name == "no scene" {
				blocks, scenes = []domain.ScriptBlock{{ID: uuid.NewString(), Kind: "raw", Text: "尚未分场的旧正文", ContentRevision: 1}}, []domain.ScriptScene{}
			}
			if name == "heading only" {
				blocks = blocks[:1]
			}
			if name == "unassigned body" {
				blocks = append(blocks, domain.ScriptBlock{ID: uuid.NewString(), Kind: "raw", Text: "未归属场次的正文", ContentRevision: 1})
			}
			target, _, revision := directorSourceTestEntity(t, s, p, project, "script", blocks, scenes)
			if name == "non-script historical document" {
				// Reproduce an existing legacy row with a structured document under
				// a non-script entity; normal current authoring cannot create it.
				if _, err = s.Pool.Exec(ctx, `UPDATE creative_entities SET type='note' WHERE id=$1`, target); err != nil {
					t.Fatal(err)
				}
			}
			scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
			for _, taskType := range []string{"shot.plan", "shot.revise"} {
				if _, err = a.Repo.DramaPreparePolicy(ctx, scope, target, taskType); err == nil || !strings.Contains(err.Error(), "DRAMA_DIRECTOR_SOURCE_") {
					t.Fatal("invalid source advertised as ready", taskType, err)
				}
				in := dramaE2EPrepare(target, taskType)
				in.ExpectedObjectRevision = revision
				if _, err = a.Repo.PrepareDrama(ctx, scope, in, configuration); err == nil || !strings.Contains(err.Error(), "DRAMA_DIRECTOR_SOURCE_") {
					t.Fatal("invalid source persisted a preparation", taskType, err)
				}
			}
			if counts := directorSourceTestCounts(t, a); counts != [3]int{} || calls.Load() != 0 {
				t.Fatal("rejected source created run/attempt/prepare or called provider", counts, calls.Load())
			}
		})
	}
}

func TestDramaDirectorSourcePGStructuredPrepareAndAdmissionRecheck(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "director-source-never-sent", APIKey: "local-trap", AllowHTTP: true}, Client: &http.Client{Transport: directorSourceTrapTransport{calls: &calls}}}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	blocks, scenes := directorSourceTestBlocks()
	target, _, revision := directorSourceTestEntity(t, s, p, project, "script", blocks, scenes)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	policy, err := a.Repo.DramaPreparePolicy(ctx, scope, target, "shot.plan")
	if err != nil || !policy.Available {
		t.Fatal("actual structured script unavailable", policy, err)
	}
	in := dramaE2EPrepare(target, "shot.plan")
	in.ExpectedObjectRevision = revision
	in.ExpectedPolicyDigest = policy.PolicyDigest
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil || prepared.Resources[0].Kind != "script" {
		t.Fatal("actual structured script did not prepare", prepared, err)
	}
	if counts := directorSourceTestCounts(t, a); counts != [3]int{0, 0, 1} || calls.Load() != 0 {
		t.Fatal("preparation dispatched", counts, calls.Load())
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE creative_entities SET type='note' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: in.Budget.MaxSteps, ApproveOutputTokensPerCall: in.Budget.MaxOutputTokens}, configuration)
	if err == nil || !strings.Contains(err.Error(), "DRAMA_DIRECTOR_SOURCE_") {
		t.Fatal("prepare-to-admit entity type change was accepted", err)
	}
	if counts := directorSourceTestCounts(t, a); counts != [3]int{0, 0, 1} || calls.Load() != 0 {
		t.Fatal("changed source admitted a run/attempt or called provider", counts, calls.Load())
	}
	// The four already available writer/reviewer tasks retain raw-note support.
	raw := create("旧文字任务仍可按原正文生成候选。")
	rawScope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, raw)
	for _, taskType := range []string{"episode.draft", "episode.revise", "script.audit", "script.recheck"} {
		if _, err = a.Repo.DramaPreparePolicy(ctx, rawScope, raw, taskType); err != nil {
			t.Fatal("director gate changed existing task policy", taskType, err)
		}
		if _, err = a.Repo.PrepareDrama(ctx, rawScope, dramaE2EPrepare(raw, taskType), configuration); err != nil {
			t.Fatal("director gate changed existing raw-note preparation", taskType, err)
		}
	}
}

func TestDramaDirectorSourcePGRejectsForgedFrozenViews(t *testing.T) {
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	blocks, scenes := directorSourceTestBlocks()
	target, _, revision := directorSourceTestEntity(t, s, p, project, "script", blocks, scenes)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	for name, change := range map[string]func([]DramaFrozenResource) []DramaFrozenResource{
		"duplicate source": func(r []DramaFrozenResource) []DramaFrozenResource { return append(r, r[0]) },
		"wrong kind":       func(r []DramaFrozenResource) []DramaFrozenResource { r[0].Kind = "entity"; return r },
		"wrong identity":   func(r []DramaFrozenResource) []DramaFrozenResource { r[0].ID = uuid.NewString(); return r },
		"wrong revision":   func(r []DramaFrozenResource) []DramaFrozenResource { r[0].Revision++; return r },
		"wrong digest":     func(r []DramaFrozenResource) []DramaFrozenResource { r[0].Digest = strings.Repeat("a", 64); return r },
		"rehashed different body": func(r []DramaFrozenResource) []DramaFrozenResource {
			var v dramaBlockRead
			_ = json.Unmarshal(r[0].Data, &v)
			v.Blocks[len(v.Blocks)-1].Text = "不是当前剧本的正文"
			r[0].Data = marshal(v)
			r[0].Digest = dramaStoreDigest(r[0].Data)
			return r
		},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := s.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			_, resources, err := dramaSourceResourcesTx(ctx, tx, scope, target, revision)
			if err != nil {
				t.Fatal(err)
			}
			if err = validateDramaDirectorSourceTx(ctx, tx, scope, target, resources); err != nil {
				t.Fatal("exact original source refused", err)
			}
			if err = validateDramaDirectorSourceTx(ctx, tx, scope, target, change(resources)); err == nil {
				t.Fatal("forged frozen source accepted")
			}
		})
	}
}
