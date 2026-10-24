package harness

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func dramaMaterializeFixture(t *testing.T) (DramaTaskBinding, map[string]any) {
	t.Helper()
	_, b := dramaRuntimeFixture()
	b.RoleID, b.TaskType, b.Generation = "episode_writer", "episode.revise", 2
	var base dramaBlockRead
	_ = json.Unmarshal(b.Resources[0].Data, &base)
	base.Blocks = append(base.Blocks, dramaScriptBlock{BlockID: "b4", Kind: "note", SceneID: "sc1", Text: "  保留原句\r\n与🙂 Unicode组合e\u0301。  "})
	base.Coverage.CoveredIDs = append(base.Coverage.CoveredIDs, "b4")
	b.Resources[0].Data = marshal(base)
	b.Resources[0].Digest = dramaStoreDigest(b.Resources[0].Data)
	p := dramaE2EPatchPayload()
	p["baseRefId"] = "script-1"
	p["patches"] = []DramaScriptPatch{
		{Op: "retire_block", BlockID: "b3", ExpectedContentRevision: 3, NewBlocks: []dramaScriptBlock{}},
		{Op: "insert_after", BlockID: "b2", ExpectedContentRevision: 3, NewBlocks: []dramaScriptBlock{{BlockID: "new-1", Kind: "action", SceneID: "sc1", Text: "他终于拿起钥匙。"}}},
		{Op: "replace_block", BlockID: "b1", ExpectedContentRevision: 3, NewBlocks: []dramaScriptBlock{{BlockID: "b1", Kind: "action", SceneID: "sc1", Text: "林青轻轻把钥匙放到桌上。"}}},
	}
	return b, p
}

func TestDramaMaterializePatchPreservesFrozenOrderAndOriginalIdentity(t *testing.T) {
	b, p := dramaMaterializeFixture(t)
	report := json.RawMessage(dramaE2ERoleResult(b.TaskType, b.InputDigest, p))
	originalBinding, originalReport := string(marshal(b)), string(report)
	candidate, err := materializeDramaCandidate(b, "original-artifact", "original-run", report)
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := []string{"b1", "b2", "new-1", "b4"}
	if !reflect.DeepEqual(candidate.View.Coverage.CoveredIDs, wantIDs) {
		t.Fatal(candidate.View)
	}
	if candidate.View.Blocks[3].Text != "  保留原句\r\n与🙂 Unicode组合e\u0301。  " || !reflect.DeepEqual(candidate.View.Blocks[1], candidate.BaseView.Blocks[1]) {
		t.Fatal("unchanged blocks were normalized", candidate.View)
	}
	if candidate.Mode != "patch" || len(candidate.Patches) != 3 || candidate.TaskID != b.TaskID || candidate.Generation != 2 || candidate.InputDigest != b.InputDigest || candidate.RunID != "original-run" || candidate.ArtifactID != "original-artifact" {
		t.Fatal(candidate)
	}
	if candidate.ArtifactDigest != dramaStoreDigest(report) || candidate.View.DocumentDigest != candidate.ArtifactDigest || candidate.BaseDocumentDigest != strings.Repeat("a", 64) || candidate.ContentDigest != dramaStoreDigest(candidate.View.Blocks) || candidate.BaseSource.Digest != b.Resources[0].Digest {
		t.Fatal("provenance mismatch", candidate)
	}
	if string(marshal(b)) != originalBinding || string(report) != originalReport {
		t.Fatal("materialization rewrote original input")
	}
	replay, err := materializeDramaCandidate(b, "original-artifact", "original-run", report)
	if err != nil || !reflect.DeepEqual(candidate, replay) {
		t.Fatal("derived view is not deterministic", replay, err)
	}
	patches := p["patches"].([]DramaScriptPatch)
	p["patches"] = []DramaScriptPatch{patches[2], patches[1], patches[0]}
	_, _, reordered, _, err := materializeDramaScript(b, marshal(p))
	if err != nil || !reflect.DeepEqual(candidate.View.Blocks, reordered) {
		t.Fatal("unrelated patch list order changed result", err)
	}
}

func TestDramaMaterializeRejectsAmbiguousOrUnboundedPatches(t *testing.T) {
	cases := map[string]func(*DramaTaskBinding, map[string]any){
		"missing base":   func(b *DramaTaskBinding, p map[string]any) { p["baseRefId"] = "absent" },
		"base digest":    func(b *DramaTaskBinding, p map[string]any) { b.Resources[0].Digest = strings.Repeat("c", 64) },
		"duplicate base": func(b *DramaTaskBinding, p map[string]any) { b.Resources = append(b.Resources, b.Resources[0]) },
		"partial base": func(b *DramaTaskBinding, p map[string]any) {
			var v dramaBlockRead
			_ = json.Unmarshal(b.Resources[0].Data, &v)
			v.Coverage.Complete = false
			b.Resources[0].Data = marshal(v)
			b.Resources[0].Digest = dramaStoreDigest(b.Resources[0].Data)
		},
		"wrong revision": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[0].ExpectedContentRevision = 4
		},
		"duplicate target": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			p["patches"] = append(v, v[0])
		},
		"unknown target": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[0].BlockID = "missing"
		},
		"inserted target": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[0].BlockID = "new-1"
		},
		"retire has new blocks": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[0].NewBlocks = v[1].NewBlocks
		},
		"replace empty": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[2].NewBlocks = []dramaScriptBlock{}
		},
		"insert empty": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[1].NewBlocks = []dramaScriptBlock{}
		},
		"reuse other original ID": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[1].NewBlocks[0].BlockID = "b3"
		},
		"duplicate inserted ID": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[1].NewBlocks = append(v[1].NewBlocks, v[1].NewBlocks[0])
		},
		"unknown operation": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[0].Op = "overwrite"
		},
		"empty result": func(b *DramaTaskBinding, p map[string]any) {
			v := []DramaScriptPatch{}
			for _, id := range []string{"b1", "b2", "b3", "b4"} {
				v = append(v, DramaScriptPatch{Op: "retire_block", BlockID: id, ExpectedContentRevision: 3, NewBlocks: []dramaScriptBlock{}})
			}
			p["patches"] = v
		},
		"overflow result": func(b *DramaTaskBinding, p map[string]any) {
			v := p["patches"].([]DramaScriptPatch)
			v[1].NewBlocks = []dramaScriptBlock{}
			for i := 0; i < 200; i++ {
				v[1].NewBlocks = append(v[1].NewBlocks, dramaScriptBlock{BlockID: uuid.NewString(), Kind: "note", SceneID: "sc1", Text: "more"})
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b, p := dramaMaterializeFixture(t)
			mutate(&b, p)
			if _, _, _, _, err := materializeDramaScript(b, marshal(p)); err == nil {
				t.Fatal("invalid patch accepted")
			}
		})
	}
}

func TestDramaMaterializeWriterRequiresChosenBaseRead(t *testing.T) {
	b, p := dramaMaterializeFixture(t)
	read, err := dramaReadFrozen(b, dramaReadArgs{InputRefID: "script-1"}, "read-original", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = validateDramaWriterPatch(b, marshal(p), []json.RawMessage{marshal(read)}); err != nil {
		t.Fatal(err)
	}
	read.DocumentDigest = strings.Repeat("d", 64)
	if err = validateDramaWriterPatch(b, marshal(p), []json.RawMessage{marshal(read)}); err == nil {
		t.Fatal("same IDs in another source authorized patch")
	}
	if err = validateDramaWriterPatch(b, marshal(p), nil); err == nil {
		t.Fatal("index alone authorized patch")
	}
}

func TestDramaMaterializeRejectsWrongRoleResultInputAndCreateCollisions(t *testing.T) {
	b, p := dramaMaterializeFixture(t)
	wrong := json.RawMessage(dramaE2ERoleResult(b.TaskType, strings.Repeat("e", 64), p))
	if _, err := materializeDramaCandidate(b, "artifact", "run", wrong); err == nil {
		t.Fatal("wrong original input digest accepted")
	}
	b.TaskType = "episode.draft"
	p["mode"], p["patches"], p["blocks"] = "create", []DramaScriptPatch{}, []dramaScriptBlock{{BlockID: "draft", Kind: "note", SceneID: "sc1", Text: "草稿"}}
	result, err := materializeDramaCandidate(b, "artifact", "run", json.RawMessage(dramaE2ERoleResult(b.TaskType, b.InputDigest, p)))
	if err != nil || result.Mode != "create" || len(result.View.Blocks) != 1 {
		t.Fatal(result, err)
	}
	p["blocks"] = []dramaScriptBlock{result.View.Blocks[0], result.View.Blocks[0]}
	if _, err = materializeDramaCandidate(b, "artifact", "run", json.RawMessage(dramaE2ERoleResult(b.TaskType, b.InputDigest, p))); err == nil {
		t.Fatal("duplicate create IDs accepted")
	}
}

func TestDramaMaterializeRecheckRequestBounds(t *testing.T) {
	request := dramaE2EPrepare(uuid.NewString(), "script.recheck")
	request.PlanID, request.ExpectedPlanRevision, request.CandidateArtifactID = uuid.NewString(), 1, uuid.NewString()
	request.RecheckFindingIDs = []string{uuid.NewString()}
	if _, err := validateDramaPrepare(request); err != nil {
		t.Fatal(err)
	}
	request.TaskType = "script.audit"
	if _, err := validateDramaPrepare(request); err == nil {
		t.Fatal("audit accepted finding closure inputs")
	}
	request.TaskType = "script.recheck"
	request.RecheckFindingIDs = append(request.RecheckFindingIDs, request.RecheckFindingIDs[0])
	if _, err := validateDramaPrepare(request); err == nil {
		t.Fatal("duplicate finding accepted")
	}
}

func TestDramaMaterializeRecheckCannotCloseOnlyPartOfFindingSet(t *testing.T) {
	writer := DramaTaskBinding{Resources: []DramaFrozenResource{{Kind: "drama_finding", ID: "finding-1"}, {Kind: "drama_finding", ID: "finding-2"}}}
	if err := validateDramaRecheckFindingSet(writer, []string{"finding-2", "finding-1"}); err != nil {
		t.Fatal("complete original finding set rejected", err)
	}
	for _, ids := range [][]string{nil, {"finding-1"}, {"finding-1", "finding-1"}, {"finding-1", "unrelated"}} {
		if err := validateDramaRecheckFindingSet(writer, ids); err == nil {
			t.Fatal("partial/changed finding set could strand later adoption", ids)
		}
	}
}
