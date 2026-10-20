package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

// This is a sound admission/receipt budget test, not a claim that it performs
// all preceding human gates. Its one explicit SQL fixture opens the sound
// stage. Real script/source, audio/doc commands, budget rows and HTTP handlers
// are used; the separate existing visual+sound chain verifies the full gates.
func TestStorySpeechBudgetHTTPLegacyTokensOriginalReceiptAndUnknownQuota(t *testing.T) {
	ctx := context.Background()
	f, svc, sc, in, calls := storySubjectsHTTPFixture(t)
	base := "/api/v1/projects/" + sc.ProjectID + "/story-method/"
	decode := func(b []byte, v any) {
		t.Helper()
		if e := json.Unmarshal(b, v); e != nil {
			t.Fatal(e)
		}
	}
	post := func(path string, body, out any, status int) []byte {
		t.Helper()
		r := request(f.api, "POST", base+path, body, f.cookie, f.csrf)
		if r.Code != status {
			t.Fatalf("%s %d want%d %s", path, r.Code, status, r.Body.String())
		}
		if out != nil {
			decode(r.Body.Bytes(), out)
		}
		return append([]byte{}, r.Body.Bytes()...)
	}
	action := func(index int) domain.StoryMethodActionIdentityV1 {
		t.Helper()
		v, e := svc.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		g := v.Groups[index]
		i := g.Items[0]
		return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: sc.BranchID, GroupID: g.ID, ItemID: i.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, ExpectedItemRevision: i.Revision, Generation: i.Generation, SourceDigest: v.SourceDigest}
	}
	v, e := svc.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	block := v.Source.Document.Blocks[1]
	step := domain.StoryMethodStepRequestV1{Action: action(0), Operation: domain.StoryMethodStructureOperationV1{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: domain.ID(), Text: "保留原稿举伞", BlockID: block.ID, Start: 0, End: len([]rune(block.Text)), Disposition: "active"}}}
	var plan domain.StoryMethodStepPlanV1
	post("step-preview", step, &plan, 200)
	var stepReceipt domain.StoryMethodStepReceiptV1
	post("steps", domain.StoryMethodExecuteStepV1{Plan: plan}, &stepReceipt, 200)
	if stepReceipt.State != "applied" {
		t.Fatal(stepReceipt)
	}
	audio, doc, line := domain.ID(), domain.ID(), domain.ID()
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	for _, c := range []domain.Command{
		textHTTPCommand(f, "entity.create", domain.Row{"id": audio, "type": "audio", "title": "真实旁白原件"}, nil, nil),
		textHTTPCommand(f, "speech.initialize", domain.Row{"id": doc, "entityId": audio}, []string{audio}, map[string]int64{audio: 1}),
		textHTTPCommand(f, "speech.voice.create", domain.Row{"id": doc, "voice": voice}, []string{audio}, map[string]int64{doc: 1}),
		textHTTPCommand(f, "speech.save", domain.Row{"id": doc, "segments": []domain.FilmSpeechSegmentEditV1{{ID: line, Text: "她在渡口举起伞。", VoiceVersionID: voice.ID}}}, []string{audio}, map[string]int64{doc: 2}),
	} {
		r := request(f.api, "POST", "/api/v1/projects/"+sc.ProjectID+"/commands", c, f.cookie, f.csrf)
		if r.Code != 200 {
			t.Fatalf("%s %d %s", c.Type, r.Code, r.Body.String())
		}
	}
	a := action(4)
	// Explicit starting-state fixture only; upstream groups are not fabricated as
	// accepted. It does not create or claim any provider or user review evidence.
	if _, e = f.store.Pool.Exec(ctx, `UPDATE story_method_groups SET state='waiting_input' WHERE id=$1`, a.GroupID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE story_method_items SET state='waiting_input',entity_id=$2 WHERE id=$1`, a.ItemID, audio); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO story_method_edit_contexts(invocation_id,item_id,action_id,audio_entity_id,selection) VALUES($1,$2,$3,$4,'{}')`, in.InvocationID, a.ItemID, step.Action.MessageID, audio); e != nil {
		t.Fatal(e)
	}
	var document domain.SpeechDocument
	var raw []byte
	var rev int64
	if e = f.store.Pool.QueryRow(ctx, `SELECT document,revision FROM speech_documents WHERE id=$1`, doc).Scan(&raw, &rev); e != nil {
		t.Fatal(e)
	}
	decode(raw, &document)
	var found bool
	voice, found = domain.SpeechVoice(document, voice.ID)
	if !found {
		t.Fatal("stored voice missing")
	}
	reading, e := domain.CheckConfirmedSpeechReading(document.Segments[0], voice, nil, nil, 600)
	if e != nil {
		t.Fatal(e)
	}
	sound := harness.StoryMethodSoundRequestV1{Action: action(4), SessionID: domain.ID(), Kind: "speech-segment", Document: domain.FilmRevisionRefV1{ID: doc, Revision: rev}, Segment: &harness.SpeechSegmentSelection{DocumentID: doc, SegmentID: line, ExpectedContentRevision: 1, VoiceVersionID: voice.ID}, ExpectedAudioDigest: reading.AudioDigest, Budget: harness.Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 256, MaxDurationSeconds: 600}}
	var soundPreview harness.StoryMethodSoundPreviewV1
	post("sound-preview", sound, &soundPreview, 200)
	original := harness.CreateStoryMethodSoundV1{Request: sound, ExpectedPreviewDigest: soundPreview.Digest}
	var oldOp string
	if e = f.store.Pool.QueryRow(ctx, `SELECT operation_id::text FROM story_method_budget_allocations WHERE invocation_id=$1 ORDER BY operation_id LIMIT 1`, in.InvocationID).Scan(&oldOp); e != nil {
		t.Fatal(e)
	}
	// Preserve an old allocation made by a real original command; only its test
	// fixture amount is set to reproduce an almost exhausted text-token budget.
	if _, e = f.store.Pool.Exec(ctx, `UPDATE story_method_budget_allocations SET allocation=jsonb_set(allocation,'{outputTokens}',to_jsonb($2::integer)),state='unknown' WHERE operation_id=$1`, oldOp, in.Budget.MaxOutputTokens-1); e != nil {
		t.Fatal(e)
	}
	readOld := func() []byte {
		t.Helper()
		var b []byte
		if e := f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(a) FROM story_method_budget_allocations a WHERE operation_id=$1`, oldOp).Scan(&b); e != nil {
			t.Fatal(e)
		}
		return b
	}
	beforeOld := readOld()
	var parentBefore []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(i) FROM story_method_invocations i WHERE invocation_id=$1`, in.InvocationID).Scan(&parentBefore); e != nil {
		t.Fatal(e)
	}
	for _, quota := range []struct {
		key   string
		limit int
	}{{"speechSegments", in.Budget.MaxSpeechSegments}, {"providerOperations", in.Budget.MaxProviderOperations}} {
		if _, e = f.store.Pool.Exec(ctx, `UPDATE story_method_budget_allocations SET allocation=jsonb_set(allocation,ARRAY[$2],to_jsonb($3::integer)) WHERE operation_id=$1`, oldOp, quota.key, quota.limit); e != nil {
			t.Fatal(e)
		}
		bad := original
		bad.Request.Action.MessageID = domain.ID()
		var p harness.StoryMethodSoundPreviewV1
		post("sound-preview", bad.Request, &p, 200)
		bad.ExpectedPreviewDigest = p.Digest
		var rejected harness.StoryMethodSoundReceiptV1
		body := post("sounds", bad, &rejected, 409)
		if rejected.State != "rejected" {
			t.Fatal(rejected)
		}
		got := request(f.api, "GET", base+"invocations/"+in.InvocationID+"/sounds/"+bad.Request.Action.MessageID+"?branchId="+sc.BranchID, nil, f.cookie, "")
		if got.Code != 200 || !bytes.Equal(body, got.Body.Bytes()) {
			t.Fatal("durable original quota rejection changed")
		}
		if _, e = f.store.Pool.Exec(ctx, `UPDATE story_method_budget_allocations SET allocation=$2::jsonb->'allocation' WHERE operation_id=$1`, oldOp, beforeOld); e != nil {
			t.Fatal(e)
		}
	}
	if !bytes.Equal(beforeOld, readOld()) {
		t.Fatal("quota checks changed old fixture allocation")
	}
	// Real TCP response-loss boundary: exactly one accepted POST, then only GET.
	replies := make(chan []byte, 1)
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == base+"sounds" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("sound admission %d %s", rr.Code, rr.Body.String())
			}
			replies <- append([]byte{}, rr.Body.Bytes()...)
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			c.Close()
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	b, _ := json.Marshal(original)
	q, _ := http.NewRequest("POST", server.URL+base+"sounds", bytes.NewReader(b))
	q.AddCookie(f.cookie)
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-CSRF-Token", f.csrf)
	resp, err := server.Client().Do(q)
	if err == nil {
		resp.Body.Close()
		t.Fatal("response was not lost")
	}
	postBytes := <-replies
	q, _ = http.NewRequest("GET", server.URL+base+"invocations/"+in.InvocationID+"/sounds/"+sound.Action.MessageID+"?branchId="+sc.BranchID, nil)
	q.AddCookie(f.cookie)
	resp, err = server.Client().Do(q)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || !bytes.Equal(postBytes, got) {
		t.Fatal("original sound GET mismatch", err)
	}
	var accepted harness.StoryMethodSoundReceiptV1
	decode(got, &accepted)
	if accepted.State != "applied" || !reflect.DeepEqual(accepted.Request, &original) {
		t.Fatal("low-text-budget TTS was rejected or original request changed", accepted)
	}
	var allocation struct{ ProviderOperations, SpeechSegments, OutputTokens int }
	if e = f.store.Pool.QueryRow(ctx, `SELECT allocation FROM story_method_budget_allocations WHERE operation_id=$1`, soundPreview.OperationID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	decode(raw, &allocation)
	if allocation.ProviderOperations != 1 || allocation.SpeechSegments != 1 || allocation.OutputTokens != 0 {
		t.Fatal("TTS charged textual output", allocation)
	}
	run, e := svc.Repo.Get(ctx, soundPreview.RunID)
	if e != nil || run.Budget != sound.Budget {
		t.Fatal("original generic Run budget changed", e)
	}
	if !bytes.Equal(beforeOld, readOld()) {
		t.Fatal("legacy allocation refunded or rewritten")
	}
	var parentAfter []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(i) FROM story_method_invocations i WHERE invocation_id=$1`, in.InvocationID).Scan(&parentAfter); e != nil {
		t.Fatal(e)
	}
	var before, after map[string]any
	decode(parentBefore, &before)
	decode(parentAfter, &after)
	if !reflect.DeepEqual(before["budget"], after["budget"]) || !reflect.DeepEqual(before["created_at"], after["created_at"]) {
		t.Fatal("parent budget/deadline changed")
	}
	if posts.Load() != 1 || calls.Load() != 0 {
		t.Fatal("receipt query resent or called provider", posts.Load(), calls.Load())
	}
}
