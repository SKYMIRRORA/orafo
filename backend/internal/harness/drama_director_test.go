package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
)

type directorEvidenceTestRow func(...any) error

func (r directorEvidenceTestRow) Scan(dest ...any) error { return r(dest...) }
func directorEvidenceValues(values ...any) pgx.Row {
	return directorEvidenceTestRow(func(dest ...any) error {
		if len(values) != len(dest) {
			return errors.New("unexpected director scan")
		}
		for i, v := range values {
			reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(v))
		}
		return nil
	})
}

type directorEvidenceTestTx struct {
	pgx.Tx
	rows      []pgx.Row
	queries   []string
	arguments [][]any
}

func (tx *directorEvidenceTestTx) QueryRow(_ context.Context, q string, args ...any) pgx.Row {
	tx.queries = append(tx.queries, q)
	tx.arguments = append(tx.arguments, args)
	if len(tx.rows) == 0 {
		return directorEvidenceTestRow(func(...any) error { return errors.New("unexpected director query") })
	}
	row := tx.rows[0]
	tx.rows = tx.rows[1:]
	return row
}

func directorEvidenceFixture(t *testing.T) (DramaTaskBinding, []json.RawMessage, json.RawMessage, json.RawMessage, json.RawMessage) {
	t.Helper()
	source := dramaBlockRead{ScriptRefID: "script-source", ScriptRevision: 3, DocumentDigest: strings.Repeat("a", 64), Blocks: []dramaScriptBlock{{BlockID: "one", Kind: "action", SceneID: "source-scene", Text: "她把信封递给来客。"}, {BlockID: "two", Kind: "action", SceneID: "source-scene", Text: "来客收好信封。"}}, SceneIDs: []string{"source-scene"}}
	source.Coverage = dramaReadCoverage{ReadReceiptID: "frozen-view", Complete: true, CoveredIDs: []string{"one", "two"}, OmittedIDs: []string{}}
	capability := json.RawMessage(`{"capabilityRefId":"director-capabilities","features":[{"featureId":"planning.text","supported":true,"adapterVerified":true,"productionValidated":false,"limits":[],"unverified":[]},{"featureId":"media.production","supported":false,"adapterVerified":false,"productionValidated":false,"limits":[],"unverified":[]},{"featureId":"media.observation","supported":false,"adapterVerified":false,"productionValidated":false,"limits":[],"unverified":[]},{"featureId":"audio.observation","supported":false,"adapterVerified":false,"productionValidated":false,"limits":[],"unverified":[]}]}`)
	b := DramaTaskBinding{TaskID: "original-task", Generation: 4, RoleID: "director", TaskType: "shot.plan", InputDigest: strings.Repeat("b", 64), Resources: []DramaFrozenResource{{InputRefID: "script-source", Kind: "script", ID: "original-document", Revision: 3, Data: marshal(source)}, {InputRefID: "director-capabilities", Kind: "capabilities", ID: "director-text-planning-v1", Revision: 1, Data: capability}}}
	for i := range b.Resources {
		b.Resources[i].Digest = dramaStoreDigest(b.Resources[i].Data)
	}
	first := source
	first.Blocks = source.Blocks[:1]
	first.Coverage = dramaReadCoverage{ReadReceiptID: "read-one", Complete: false, CoveredIDs: []string{"one"}, OmittedIDs: []string{"two"}}
	second := source
	second.Blocks = source.Blocks[1:]
	second.Coverage = dramaReadCoverage{ReadReceiptID: "read-two", Complete: true, CoveredIDs: []string{"two"}, OmittedIDs: []string{}}
	scene := json.RawMessage(`{"kind":"scene_design","sceneId":"source-scene","scriptRefId":"script-source","beats":[{"beatId":"b1","actorId":"giver","objective":"递信","tactic":"伸手","trigger":"来客看向信封","reactionActorIds":["receiver"],"visibleEvidence":["信封离手"]}],"layout":{"coordinateBasis":"planning","entities":[{"entityId":"giver","x":0,"y":0,"facing":"东"},{"entityId":"receiver","x":2,"y":0,"facing":"西"}],"axisEndpoints":["giver","receiver"],"cameraRegions":["南侧"],"lightSources":["窗光"]},"events":[{"eventId":"e1","actorId":"giver","targetId":"receiver","preconditions":[],"effect":"信封交到来客手中","afterEventIds":[],"visibilityRequirements":["双手与信封"]}],"knowledgeReveals":[],"openDecisions":[]}`)
	coverage := json.RawMessage(`{"kind":"coverage_plan","sceneDesignRefId":"actual-scene-proposal","coverage":[{"beatId":"b1","primaryShotIds":["s1"],"backupShotIds":[],"evidenceRequirement":"交接可见","reactionActorId":"receiver"}],"screenDirectionExceptions":[],"uncoveredBeatIds":[],"openDecisions":[]}`)
	plan := json.RawMessage(`{"kind":"shot_plan","sceneDesignRefId":"actual-scene-proposal","coverageRefId":"actual-coverage-proposal","shots":[{"shotId":"s1","beatIds":["b1"],"framing":"中景","cameraRegion":"南侧","cameraPath":"固定","eventIds":["e1"],"actorRequirements":["伸手接信"],"mustBeVisible":["信封"],"plannedStartStateIds":[],"plannedEndStateIds":[],"dependencyBasis":"planned","audioRoute":"voiceover","capabilityRefId":"director-capabilities","audioInputRefIds":[],"timing":{"rateNumerator":24,"rateDenominator":1,"startFrame":0,"durationFrames":144,"headHandleFrames":0,"tailHandleFrames":0},"hardConstraints":["不越轴"],"softTargets":[],"forbiddenResults":[],"executionBlockers":["媒体执行未接入"]}],"impactTargets":[],"openDecisions":[]}`)
	return b, []json.RawMessage{marshal(first), marshal(second)}, scene, coverage, plan
}

func TestDramaDirectorReadRequiresActualCompleteExactSource(t *testing.T) {
	b, receipts, _, _, _ := directorEvidenceFixture(t)
	if _, err := dramaDirectorReadSource(b, receipts); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*DramaTaskBinding, *[]json.RawMessage){
		"missing read": func(_ *DramaTaskBinding, r *[]json.RawMessage) { *r = nil },
		"partial read": func(_ *DramaTaskBinding, r *[]json.RawMessage) { *r = (*r)[:1] },
		"same ID different content": func(_ *DramaTaskBinding, r *[]json.RawMessage) {
			var v dramaBlockRead
			_ = json.Unmarshal((*r)[1], &v)
			v.Blocks[0].Text = "并未读取原句"
			(*r)[1] = marshal(v)
		},
		"same blocks wrong revision": func(_ *DramaTaskBinding, r *[]json.RawMessage) {
			for i := range *r {
				var v dramaBlockRead
				_ = json.Unmarshal((*r)[i], &v)
				v.ScriptRevision = 2
				(*r)[i] = marshal(v)
			}
		},
		"tampered frozen digest": func(b *DramaTaskBinding, _ *[]json.RawMessage) { b.Resources[0].Digest = strings.Repeat("0", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			bb, rr, _, _, _ := directorEvidenceFixture(t)
			change(&bb, &rr)
			if _, err := dramaDirectorReadSource(bb, rr); err == nil {
				t.Fatal("metadata substituted for original consumption")
			}
		})
	}
}

func TestDramaDirectorEvidenceStagesResolveOnlyOriginalTaskGeneration(t *testing.T) {
	b, receipts, scene, coverage, plan := directorEvidenceFixture(t)
	for _, stage := range []struct {
		op      string
		payload json.RawMessage
		rows    []pgx.Row
	}{
		{"drama.scene.design.propose", scene, []pgx.Row{directorEvidenceValues(true)}},
		{"drama.scene.coverage.propose", coverage, []pgx.Row{directorEvidenceValues(true), directorEvidenceValues(scene, dramaStoreDigest(scene))}},
		{"drama.shots.plan.propose", plan, []pgx.Row{directorEvidenceValues(true), directorEvidenceValues(scene, dramaStoreDigest(scene)), directorEvidenceValues(coverage, dramaStoreDigest(coverage))}},
		{"drama.role.result", plan, []pgx.Row{directorEvidenceValues(true), directorEvidenceValues(scene, dramaStoreDigest(scene)), directorEvidenceValues(coverage, dramaStoreDigest(coverage)), directorEvidenceValues(true)}},
	} {
		t.Run(stage.op, func(t *testing.T) {
			tx := &directorEvidenceTestTx{rows: stage.rows}
			if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b, stage.op, stage.payload, receipts); err != nil {
				t.Fatal(err)
			}
			for i, q := range tx.queries {
				args := tx.arguments[i]
				if strings.Contains(q, "WHERE id=$1") {
					if !strings.Contains(q, "task_id=$2 AND generation=$3 AND input_digest=$4 AND operation_id=$5") || args[1] != b.TaskID || args[2] != b.Generation || args[3] != b.InputDigest {
						t.Fatal("proposal lookup lost original scope", q, args)
					}
				} else if !strings.Contains(q, "task_id=$1 AND generation=$2 AND input_digest=$3") || args[0] != b.TaskID || args[1] != b.Generation || args[2] != b.InputDigest {
					t.Fatal("evidence lookup lost original scope", q, args)
				}
			}
		})
	}
}

func TestDramaDirectorEvidenceRejectsMissingOriginalProposalAndFinalRewrite(t *testing.T) {
	b, receipts, scene, coverage, plan := directorEvidenceFixture(t)
	t.Run("foreign task proposal is absent", func(t *testing.T) {
		tx := &directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(true), directorEvidenceTestRow(func(...any) error { return pgx.ErrNoRows })}}
		if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b, "drama.scene.coverage.propose", coverage, receipts); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal("foreign proposal accepted", err)
		}
	})
	t.Run("final cannot silently change saved plan", func(t *testing.T) {
		tx := &directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(true), directorEvidenceValues(scene, dramaStoreDigest(scene)), directorEvidenceValues(coverage, dramaStoreDigest(coverage)), directorEvidenceValues(false)}}
		if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b, "drama.role.result", plan, receipts); err == nil {
			t.Fatal("unsaved final rewrite accepted")
		}
	})
	t.Run("capability not actually read", func(t *testing.T) {
		tx := &directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(false)}}
		if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b, "drama.scene.design.propose", scene, receipts); err == nil {
			t.Fatal("capability metadata counted as actual read")
		}
	})
	t.Run("tampered proposal digest", func(t *testing.T) {
		tx := &directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(true), directorEvidenceValues(scene, strings.Repeat("0", 64))}}
		if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b, "drama.scene.coverage.propose", coverage, receipts); err == nil {
			t.Fatal("changed original proposal accepted")
		}
	})
	t.Run("wrong frozen source scene", func(t *testing.T) {
		var s data.DramaDirectorScene
		_ = json.Unmarshal(scene, &s)
		s.SceneID = "invented"
		tx := &directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(true)}}
		if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b, "drama.scene.design.propose", marshal(s), receipts); err == nil {
			t.Fatal("unread scene accepted")
		}
	})
	t.Run("other task cannot borrow director tools", func(t *testing.T) {
		bb := b
		bb.TaskType = "scene.blocking"
		if err := validateDramaDirectorEvidenceTx(context.Background(), nil, bb, "drama.scene.design.propose", scene, receipts); err == nil {
			t.Fatal("unavailable task expanded")
		}
	})
}
