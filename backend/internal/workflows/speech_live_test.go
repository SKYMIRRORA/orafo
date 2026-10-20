package workflows

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Real PG and Temporal, isolated OS worker killed and restarted. Provider HTTP
// is a local contract mock; this does not validate generated speech quality.
func TestLiveSpeechSentencesParallelRecoveryAndAssembly(t *testing.T) {
	liveSpeechSentences(t, false)
}

func TestLivePronunciationFrozenParallelRecoveryAndAssembly(t *testing.T) {
	liveSpeechSentences(t, true)
}

func liveSpeechSentences(t *testing.T, pronunciation bool) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("actual PG and Temporal required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "speech_live_" + strings.ReplaceAll(domain.ID(), "-", "")[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(database)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	}()
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "speech-live-owner", "isolated-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	project, e := store.CreateProject(ctx, p, "isolated sentence production", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	entity, document, voice, role := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	command := func(kind string, body domain.Row, revs map[string]int64) {
		t.Helper()
		raw, _ := json.Marshal(body)
		_, e := store.Execute(ctx, p, domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: revs, Payload: raw})
		if e != nil {
			t.Fatalf("%s %v", kind, e)
		}
	}
	command("entity.create", domain.Row{"id": entity, "type": "audio", "title": "逐句并行测试"}, nil)
	command("speech.initialize", domain.Row{"id": document, "entityId": entity}, map[string]int64{entity: 1})
	command("speech.voice.create", domain.Row{"id": document, "voice": domain.VoiceVersion{ID: voice, RoleID: role, Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}}, map[string]int64{document: 1})
	lines := []domain.Row{{"id": domain.ID(), "text": "甲句保留", "voiceVersionId": voice, "pauseAfterMs": 100}, {"id": domain.ID(), "text": "乙句保留", "voiceVersionId": voice, "pauseAfterMs": 200}}
	command("speech.save", domain.Row{"id": document, "segments": lines}, map[string]int64{document: 2})
	readingIDs := map[string]string{}
	dictionary, term := domain.ID(), domain.ID()
	dictionaryRevision := int64(0)
	documentRevision := func() int64 {
		var rev int64
		if e := pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, document).Scan(&rev); e != nil {
			t.Fatal(e)
		}
		return rev
	}
	setRule := func(replacement string) {
		command("pronunciation.entry.save", domain.Row{"dictionaryId": dictionary, "entry": domain.Row{"termId": term, "match": "保留", "replacement": replacement, "adapter": domain.PronunciationPlainText}}, map[string]int64{dictionary: dictionaryRevision})
		dictionaryRevision++
	}
	confirmReadings := func() {
		var raw []byte
		if e := pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, document).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		var d domain.SpeechDocument
		json.Unmarshal(raw, &d)
		_, rules, e := data.PronunciationRules(ctx, pool, p.WorkspaceID, project.ID, project.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		selections := []domain.Row{}
		for _, line := range d.Segments {
			preview, e := domain.PreviewSpeechReading(line, d.Voices[0], rules, 600)
			if e != nil || !preview.Ready {
				t.Fatalf("preview %v %+v", e, preview)
			}
			selections = append(selections, domain.Row{"documentId": document, "segmentId": line.ID, "previewDigest": preview.PreviewDigest})
		}
		command("pronunciation.confirm", domain.Row{"dictionaryId": dictionary, "selections": selections}, map[string]int64{dictionary: dictionaryRevision, document: documentRevision()})
		if e := pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, document).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		json.Unmarshal(raw, &d)
		for _, line := range d.Segments {
			readingIDs[line.ID] = line.Reading.ID
		}
	}
	if pronunciation {
		setRule("欧拉佛")
		confirmReadings()
	}
	root := t.TempDir()
	wavPath := filepath.Join(root, "source.wav")
	if out, e := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=0.5", "-c:a", "pcm_s16le", wavPath).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	wav, e := os.ReadFile(wavPath)
	if e != nil {
		t.Fatal(e)
	}
	var available atomic.Bool
	var posts atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			var body struct{ Input struct{ Text string } }
			json.NewDecoder(r.Body).Decode(&body)
			id := "a"
			if strings.HasPrefix(body.Input.Text, "乙句") {
				id = "b"
			}
			if pronunciation && body.Input.Text != "甲句欧拉佛" && body.Input.Text != "乙句欧拉佛" {
				t.Errorf("frozen pronunciation text not sent: %s", body.Input.Text)
			}
			json.NewEncoder(w).Encode(domain.Row{"request_id": id, "output": domain.Row{"audio": domain.Row{"url": server.URL + "/" + id + ".wav"}}})
			return
		}
		if r.URL.Path == "/b.wav" && !available.Load() {
			w.WriteHeader(503)
			return
		}
		w.Write(wav)
	}))
	defer server.Close()
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "orafo-speech-test-" + domain.ID()
	repo := harness.NewRepository(pool)
	start := func() func() {
		t.Helper()
		ready := filepath.Join(t.TempDir(), "ready")
		log, e := os.Create(filepath.Join(t.TempDir(), "worker.log"))
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestMediaWorkerProcessHelper$", "-test.v")
		cmd.Env = append(os.Environ(), "ORAFO_TEST_MEDIA_CHILD=true", "ORAFO_TEST_MEDIA_SCHEMA="+schema, "ORAFO_TEST_MEDIA_QUEUE="+queue, "ORAFO_TEST_MEDIA_READY="+ready, "ORAFO_TEST_MEDIA_URL="+server.URL, "ORAFO_TEST_MEDIA_ROOT="+root)
		cmd.Stdout = log
		cmd.Stderr = log
		if e = cmd.Start(); e != nil {
			t.Fatal(e)
		}
		var once sync.Once
		stop := func() { once.Do(func() { cmd.Process.Kill(); cmd.Wait(); log.Close() }) }
		t.Cleanup(stop)
		for {
			if _, e = os.Stat(ready); e == nil {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal("worker startup timeout")
			case <-time.After(40 * time.Millisecond):
			}
		}
		return stop
	}
	stop := start()
	defer func() { stop() }()
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: server.URL + "/speech", Model: "qwen3-tts-flash", APIKey: "mock-only", AllowHTTP: true}, SpeechProtocol: "dashscope"}
	svc := harness.NewService(pool, nil, g)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, ws, actor, pr string) error { return store.CheckProject(c, p, pr) })
	launch := func(path string, body domain.Row) harness.Run {
		t.Helper()
		raw, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", path, bytes.NewReader(raw)))
		if rec.Code != 202 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		var run harness.Run
		json.Unmarshal(rec.Body.Bytes(), &run)
		execution, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "speech-test-" + run.ID, TaskQueue: queue}, WorkflowName, CreativeInput{RunID: run.ID})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { tc.TerminateWorkflow(context.Background(), execution.GetID(), "", "isolated speech cleanup") })
		return run
	}
	wait := func(id string, state harness.State) harness.Run {
		t.Helper()
		for {
			run, e := repo.Get(ctx, id)
			if e != nil {
				t.Fatal(e)
			}
			if run.State == state {
				return run
			}
			select {
			case <-ctx.Done():
				t.Fatalf("wait %s: state=%s reason=%s", state, run.State, run.Reason)
			case <-time.After(60 * time.Millisecond):
			}
		}
	}
	runs := []harness.Run{}
	for _, line := range lines {
		selection := domain.Row{"documentId": document, "segmentId": line["id"], "expectedContentRevision": 1, "voiceVersionId": voice}
		if pronunciation {
			selection["readingId"] = readingIDs[domain.String(line, "id")]
		}
		runs = append(runs, launch("/runs", domain.Row{"id": domain.ID(), "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": entity, "mode": "delegate", "modality": "speech", "speechSegment": selection, "budget": domain.Row{"maxSteps": 1, "maxAudio": 1, "maxOutputTokens": 1, "maxDurationSeconds": 300}}))
	}
	first := wait(runs[0].ID, harness.Succeeded)
	wait(runs[1].ID, harness.WaitingInput)
	if posts.Load() != 2 {
		t.Fatal("wrong paid intent count", posts.Load())
	}
	stop()
	if pronunciation {
		setRule("新读法")
	} else {
		lines[1]["text"] = "乙句新方向"
		command("speech.save", domain.Row{"id": document, "segments": lines}, map[string]int64{document: documentRevision()})
	}
	available.Store(true)
	receipt, e := repo.AcceptInput(ctx, harness.Input{MessageID: domain.ID(), RunID: runs[1].ID, Kind: "resume", ExpectedPlanRevision: 1})
	if e != nil || receipt.Receipt != "received" {
		t.Fatal(receipt, e)
	}
	stop = start()
	if e = tc.SignalWorkflow(ctx, "speech-test-"+runs[1].ID, "", SignalName, receipt.MessageID); e != nil {
		t.Fatal(e)
	}
	second := wait(runs[1].ID, harness.Succeeded)
	if posts.Load() != 2 {
		t.Fatal("restart repeated provider POST")
	}
	confirmed, e := repo.Input(ctx, receipt.MessageID)
	if e != nil || confirmed.Receipt != "applied" {
		t.Fatal("resume receipt not applied", e)
	}
	var firstAsset string
	if e = pool.QueryRow(ctx, `SELECT asset_id FROM takes WHERE id=$1`, strings.TrimPrefix(first.Result.ArtifactRefs[0], "take:")).Scan(&firstAsset); e != nil {
		t.Fatal(e)
	}
	var stale bool
	if e = pool.QueryRow(ctx, `SELECT (provenance->>'stale')::boolean FROM takes WHERE id=$1`, strings.TrimPrefix(second.Result.ArtifactRefs[0], "take:")).Scan(&stale); e != nil || !stale {
		t.Fatal("late candidate not stale", e)
	}
	if pronunciation {
		setRule("欧拉佛")
		confirmReadings()
	} else {
		lines[1]["text"] = "乙句保留"
		command("speech.save", domain.Row{"id": document, "segments": lines}, map[string]int64{document: documentRevision()})
	}
	rev := documentRevision()
	for i, run := range []harness.Run{first, second} {
		take := strings.TrimPrefix(run.Result.ArtifactRefs[0], "take:")
		command("speech.adopt", domain.Row{"id": document, "segmentId": lines[i]["id"], "takeId": take}, map[string]int64{document: rev, take: 1})
		rev++
	}
	assembly := launch("/speech-documents/assemble", domain.Row{"id": domain.ID(), "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": entity, "documentId": document, "expectedRevision": rev})
	done := wait(assembly.ID, harness.Succeeded)
	if len(done.Result.ArtifactRefs) != 1 || posts.Load() != 2 {
		t.Fatal("assembly called model or lost output")
	}
	var count, selected int
	pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected) FROM takes WHERE project_id=$1`, project.ID).Scan(&count, &selected)
	if count != 3 || selected != 0 {
		t.Fatal("unexpected global adoption/duplicates", count, selected)
	}
	var preserved string
	pool.QueryRow(ctx, `SELECT asset_id FROM takes WHERE id=$1`, strings.TrimPrefix(first.Result.ArtifactRefs[0], "take:")).Scan(&preserved)
	if firstAsset != preserved {
		t.Fatal("sibling original asset changed")
	}
	t.Log("real Temporal parallel sentence runs, partial success retained, OS worker kill/restart, exactly2 mock generation POSTs, GET receipt recovery, stale late output, explicit per-line adoption, no-model FFmpeg assembly candidate passed")
}
