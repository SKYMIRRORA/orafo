package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestCreationVersionUnreviewedArchiveRoundTripKeepsReviewGate(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "未审字幕工程回开", "password": "archive-review-test-only"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(ss, "csrfToken")
	created := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "待复核字幕固定版", "kind": "narrative"}, cookie, csrf), 201)
	project, branch, caption := domain.String(created, "id"), domain.String(created, "branchId"), domain.ID()
	p := data.Principal{UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), WorkspaceID: domain.String(created, "workspaceId"), Role: "owner"}
	source, err := store.Snapshot(ctx, p, project)
	if err != nil {
		t.Fatal(err)
	}
	usage, entity := domain.String(source.Clips[0], "id"), domain.String(source.Clips[0], "entityId")
	// A real one-second mono PCM16 WAV, with fixture-only transcript metadata.
	// No ASR request or Runtime Run is created by this archive regression.
	wav := make([]byte, 44+32000)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], 16000)
	binary.LittleEndian.PutUint32(wav[28:], 32000)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], 32000)
	asset, take, err := api.Assets.RegisterOperation(ctx, p, project, entity, "unreviewed-source", "合成静音一秒.wav", "", bytes.NewReader(wav))
	if err != nil {
		t.Fatal(err)
	}
	transcript, segment := domain.ID(), domain.ID()
	sourceBody, _ := json.Marshal(domain.TranscriptSource{EntityID: entity, EntityRevision: 1, TakeID: take.ID, TakeRevision: 1, AssetID: asset.ID, SHA256: asset.SHA256, Name: "合成静音一秒.wav", MIME: "audio/wav", DurationTick: 1000, StartTick: 0, EndTick: 1000, Timebase: 1000})
	document, _ := json.Marshal(domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Segments: []domain.TranscriptSegment{{ID: segment, StartTick: 0, EndTick: 1000, Text: "待复核原字幕", SpeakerID: "speaker-1", Alignment: "provider"}}, Speakers: []domain.TranscriptSpeaker{{ID: "speaker-1", Label: "说话人一"}}})
	if _, err := store.Pool.Exec(ctx, `INSERT INTO transcription_jobs(id,workspace_id,project_id,branch_id,actor_id,source,state,language,granularity) VALUES($1,$2,$3,$4,$5,$6,'ready','zh','sentence')`, transcript, p.WorkspaceID, project, branch, p.UserID, sourceBody); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6)`, transcript, p.WorkspaceID, project, branch, sourceBody, document); err != nil {
		t.Fatal(err)
	}
	anchor, _ := json.Marshal(domain.Row{"needsReview": true, "transcriptId": transcript, "transcriptRevision": 1, "usageId": usage, "usageRevision": 1, "takeId": take.ID, "assetId": asset.ID, "segmentId": segment, "sourceStartTick": 0, "sourceEndTick": 1000})
	if _, err := store.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text,source_anchor) VALUES($1,$2,$3,$4,$5,0,1000,'待复核原字幕',$6)`, caption, created["workspaceId"], project, branch, created["timelineId"], anchor); err != nil {
		t.Fatal(err)
	}
	source, err = store.Snapshot(ctx, p, project)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/projects/" + project
	version := asRow(t, request(api, "POST", base+"/creation-versions", domain.Row{"operationId": domain.ID(), "name": "未审字幕版", "branchId": branch, "expectedRevision": source.Project.Revision}, cookie, csrf), 201)
	exported := request(api, "GET", base+"/creation-versions/"+domain.String(version, "id")+"/archive", nil, cookie, "")
	if exported.Code != 200 {
		t.Fatal(exported.Code, exported.Body.String())
	}
	zipBytes := append([]byte(nil), exported.Body.Bytes()...)
	changeCaption := func(files map[string][]byte, edit func(domain.Row)) {
		t.Helper()
		var snapshot domain.Snapshot
		if err := json.Unmarshal(files["project.orafo.json"], &snapshot); err != nil {
			t.Fatal(err)
		}
		edit(snapshot.Captions[0])
		var err error
		files["project.orafo.json"], err = json.Marshal(snapshot)
		if err != nil {
			t.Fatal(err)
		}
	}
	imported := asRow(t, importRequest(api, zipBytes, "回开继续校字幕", "unreviewed-roundtrip", cookie, csrf), 201)
	newProject := domain.DecodeRow(imported["project"])
	newID, newBranch := domain.String(newProject, "id"), domain.String(newProject, "branchId")
	idMap := domain.DecodeRow(imported["idMap"])
	read := request(api, "GET", "/api/v1/projects/"+newID, nil, cookie, "")
	if read.Code != 200 {
		t.Fatal(read.Code, read.Body.String())
	}
	var restored domain.Snapshot
	if err := json.Unmarshal(read.Body.Bytes(), &restored); err != nil {
		t.Fatal(err)
	}
	if newID == project || newBranch == branch || len(restored.Captions) != 1 || domain.String(restored.Captions[0], "id") != domain.String(idMap, caption) || domain.String(restored.Captions[0], "text") != "待复核原字幕" {
		t.Fatal("editable caption identity or text lost", restored.Captions)
	}
	if domain.DecodeRow(restored.Captions[0]["sourceAnchor"])["needsReview"] != true || len(data.CaptionReviewIDs(restored)) != 1 {
		t.Fatal("unreviewed mirror became an approved caption", restored.Captions)
	}
	media := request(api, "GET", "/api/v1/assets/"+domain.String(idMap, asset.ID)+"/file", nil, cookie, "")
	if media.Code != 200 || !bytes.Equal(media.Body.Bytes(), wav) {
		t.Fatal("imported source bytes changed", media.Code)
	}
	blocked := request(api, "GET", "/api/v1/projects/"+newID+"/export?format=srt&branchId="+newBranch, nil, cookie, "")
	if blocked.Code < 400 || !strings.Contains(blocked.Body.String(), "caption_review_required") || blocked.Header().Get("Content-Disposition") != "" {
		t.Fatal("import opened the delivery gate", blocked.Code, blocked.Body.String())
	}
	var runs int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1 OR project_id=$2`, project, newID).Scan(&runs); err != nil || runs != 0 {
		t.Fatal("export/import dispatched a Run", runs, err)
	}
	for _, name := range []string{"snake anchor keeps review gate", "equal dual anchors keep review gate"} {
		t.Run(name, func(t *testing.T) {
			archive := rewriteArchive(t, zipBytes, func(files map[string][]byte) {
				changeCaption(files, func(caption domain.Row) {
					caption["source_anchor"] = caption["sourceAnchor"]
					if name == "snake anchor keeps review gate" {
						delete(caption, "sourceAnchor")
					}
				})
			})
			result := asRow(t, importRequest(api, archive, "别名仍需复核", domain.ID(), cookie, csrf), 201)
			importedProject := domain.DecodeRow(result["project"])
			importedID, importedBranch := domain.String(importedProject, "id"), domain.String(importedProject, "branchId")
			read := request(api, "GET", "/api/v1/projects/"+importedID, nil, cookie, "")
			if read.Code != 200 {
				t.Fatal(read.Code, read.Body.String())
			}
			var snapshot domain.Snapshot
			if err := json.Unmarshal(read.Body.Bytes(), &snapshot); err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Captions) != 1 || domain.DecodeRow(snapshot.Captions[0]["sourceAnchor"])["needsReview"] != true || len(data.CaptionReviewIDs(snapshot)) != 1 {
				t.Fatal("caption alias lost its persisted review anchor", snapshot.Captions)
			}
			for _, format := range []string{"srt", "vtt"} {
				blocked := request(api, "GET", "/api/v1/projects/"+importedID+"/export?format="+format+"&branchId="+importedBranch, nil, cookie, "")
				if blocked.Code < 400 || !strings.Contains(blocked.Body.String(), "caption_review_required") || blocked.Header().Get("Content-Disposition") != "" {
					t.Fatal("caption alias opened the delivery gate", format, blocked.Code, blocked.Body.String())
				}
			}
			var runs int
			if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, importedID).Scan(&runs); err != nil || runs != 0 {
				t.Fatal("caption alias import dispatched a Run", runs, err)
			}
		})
	}
	// These fields describe the frozen authoring graph. A ZIP member name cannot
	// grant a review approval, invent a missing caption, or widen the allowlist.
	changeManifest := func(files map[string][]byte, edit func(*archiveManifest)) {
		t.Helper()
		var manifest archiveManifest
		if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
			t.Fatal(err)
		}
		edit(&manifest)
		var err error
		files["manifest.json"], err = json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
	}
	clearAnchor := func(files map[string][]byte) {
		t.Helper()
		changeCaption(files, func(caption domain.Row) { caption["sourceAnchor"] = domain.Row{} })
	}
	countProjects := func() int {
		t.Helper()
		var n int
		if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM projects`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := countProjects()
	cases := map[string]func(map[string][]byte){
		"unreviewed members without marker": func(files map[string][]byte) {
			changeManifest(files, func(m *archiveManifest) { m.CaptionReviewRequired = false; m.CaptionReviewIDs = nil })
		},
		"unreviewed members on an ordinary graph": func(files map[string][]byte) {
			changeManifest(files, func(m *archiveManifest) { m.CaptionReviewRequired = false; m.CaptionReviewIDs = nil })
			clearAnchor(files)
		},
		"missing review identity": func(files map[string][]byte) {
			changeManifest(files, func(m *archiveManifest) { m.CaptionReviewIDs = nil })
		},
		"foreign review identity": func(files map[string][]byte) {
			changeManifest(files, func(m *archiveManifest) { m.CaptionReviewIDs = []string{domain.ID()} })
		},
		"duplicate review identity": func(files map[string][]byte) {
			changeManifest(files, func(m *archiveManifest) { m.CaptionReviewIDs = []string{caption, caption} })
		},
		"conflicting anchor aliases": func(files map[string][]byte) {
			changeCaption(files, func(caption domain.Row) {
				alias := domain.DecodeRow(caption["sourceAnchor"])
				alias["needsReview"] = false
				caption["source_anchor"] = alias
			})
		},
		"empty canonical with snake review anchor": func(files map[string][]byte) {
			changeCaption(files, func(caption domain.Row) {
				caption["source_anchor"] = caption["sourceAnchor"]
				caption["sourceAnchor"] = domain.Row{}
			})
		},
		"null canonical with snake review anchor": func(files map[string][]byte) {
			changeCaption(files, func(caption domain.Row) {
				caption["source_anchor"] = caption["sourceAnchor"]
				caption["sourceAnchor"] = nil
			})
		},
		"non-object anchor alias": func(files map[string][]byte) {
			changeCaption(files, func(caption domain.Row) {
				caption["source_anchor"] = []any{caption["sourceAnchor"]}
			})
		},
		"snake anchor with foreign transcript": func(files map[string][]byte) {
			changeCaption(files, func(caption domain.Row) {
				anchor := domain.DecodeRow(caption["sourceAnchor"])
				anchor["transcriptId"] = domain.ID()
				caption["source_anchor"] = anchor
				delete(caption, "sourceAnchor")
			})
		},
		"snake anchor with foreign usage": func(files map[string][]byte) {
			changeCaption(files, func(caption domain.Row) {
				anchor := domain.DecodeRow(caption["sourceAnchor"])
				anchor["usageId"] = domain.ID()
				caption["source_anchor"] = anchor
				delete(caption, "sourceAnchor")
			})
		},
		"marker disagrees with snapshot":                clearAnchor,
		"approved mirror mixed into unreviewed package": func(files map[string][]byte) { files["captions.srt"] = []byte("not approved") },
		"additional member":                             func(files map[string][]byte) { files["unregistered.txt"] = []byte("not a project member") },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			bad := rewriteArchive(t, zipBytes, edit)
			out := importRequest(api, bad, "不能部分导入", domain.ID(), cookie, csrf)
			if out.Code < 400 || !strings.Contains(out.Body.String(), "invalid_archive") {
				t.Fatal("inconsistent review package accepted", out.Code, out.Body.String())
			}
			if countProjects() != before {
				t.Fatal("invalid review package left a partial project")
			}
		})
	}
}
