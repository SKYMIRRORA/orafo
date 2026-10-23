package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func nodePosterTestGoal(project, target, instruction string, recent []CanvasConversationTurnV1) string {
	return "[[xiaopai-assistant:v1]]\nExisting poster planner instructions remain unchanged.\n下面JSON为用户材料：\n" + string(marshal(map[string]any{
		"source":      map[string]any{"projectId": project, "selectedId": target, "posterEditor": map[string]any{"projectId": project, "cardId": target, "revision": "original-layout-revision"}},
		"instruction": strings.TrimSpace(instruction), "recentMessages": recent,
	}))
}

func TestNodeConversationPosterSelectionMatchesOriginalCompiler(t *testing.T) {
	project, target, thread := uuid.NewString(), uuid.NewString(), uuid.NewString()
	makeOriginal := func() (Run, NodeConversationSelection) {
		instruction := "  preserve original poster request  "
		return Run{ID: uuid.NewString(), Scope: Scope{ProjectID: project, ObjectIDs: []string{target}}, Goal: nodePosterTestGoal(project, target, instruction, []CanvasConversationTurnV1{}), Modality: "text", Mode: "delegate"}, NodeConversationSelection{ThreadID: thread, BaseHead: "0", Instruction: instruction, CreativeMode: "general", Section: "poster"}
	}
	run, selection := makeOriginal()
	if err := prepareNodeConversation(&run, &selection); err != nil || run.NodeConversation == nil || run.NodeConversation.Instruction != selection.Instruction || run.NodeConversation.Section != "poster" {
		t.Fatal("original poster request did not bind verbatim", err, run.NodeConversation)
	}
	for _, change := range []func(*Run, *NodeConversationSelection){
		func(r *Run, _ *NodeConversationSelection) {
			r.Goal = nodePosterTestGoal(uuid.NewString(), target, selection.Instruction, []CanvasConversationTurnV1{})
		},
		func(r *Run, _ *NodeConversationSelection) {
			r.Goal = nodePosterTestGoal(project, uuid.NewString(), selection.Instruction, []CanvasConversationTurnV1{})
		},
		func(_ *Run, s *NodeConversationSelection) { s.Instruction = "different accepted user words" },
		func(_ *Run, s *NodeConversationSelection) { s.CreativeMode = "screenwriter" },
		func(_ *Run, s *NodeConversationSelection) { s.Task = "original" },
		func(_ *Run, s *NodeConversationSelection) { s.Section = "outline" },
		func(r *Run, _ *NodeConversationSelection) { r.SkillRef = "cannot-add-a-method" },
		func(r *Run, _ *NodeConversationSelection) { r.Goal = "ordinary generic run" },
	} {
		run, selection = makeOriginal()
		change(&run, &selection)
		if err := prepareNodeConversation(&run, &selection); err == nil || run.NodeConversation != nil {
			t.Fatal("mismatched poster identity, request or execution scope admitted", run, selection)
		}
	}
}

func TestNodeConversationPosterDurableOriginalScopeAndPrivateRecovery(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("poster target already in original project")
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, target)
	instruction := "  only discuss the selected original layout\nkeep its text  "
	makeRequest := func(id, head, text string, recent []CanvasConversationTurnV1) CreateRunRequest {
		return CreateRunRequest{ID: id, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: nodePosterTestGoal(project.ID, target, text, recent), Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 4000, MaxDurationSeconds: 300}, NodeConversation: &NodeConversationSelection{ThreadID: c.ID, BaseHead: head, Instruction: text, CreativeMode: "general", Section: "poster"}}
	}
	id := uuid.NewString()
	request := makeRequest(id, "0", instruction, []CanvasConversationTurnV1{})
	w := personalHTTP(t, s, "POST", "/runs", request, "")
	var accepted Run
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &accepted) != nil || accepted.NodeConversation == nil || accepted.NodeConversation.Instruction != instruction || len(accepted.Scope.AllowedTools) != 0 || keepTextDraft(accepted) {
		t.Fatalf("poster original admission=%d %s", w.Code, w.Body.String())
	}
	w = personalHTTP(t, s, "POST", "/runs", request, "")
	if w.Code != 202 {
		t.Fatal("poster same-ID replay failed", w.Code, w.Body.String())
	}
	reply := strings.Repeat("original poster reply🙂", 100)
	nodeTestFinish(t, store.Pool, id, Succeeded, string(marshal(map[string]any{"reply": reply, "steps": []any{}, "proposal": nil, "issues": []string{}})))
	w = personalHTTP(t, s, "GET", "/node-conversations/"+c.ID+"/turns/by-run/"+id, nil, "")
	var original struct {
		Turn NodeConversationTurn `json:"turn"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &original) != nil || original.Turn.Instruction != instruction || original.Turn.Run == nil || original.Turn.Run.Goal != request.Goal {
		t.Fatalf("poster original recovery=%d %s", w.Code, w.Body.String())
	}
	var stored struct {
		Reply string `json:"reply"`
	}
	if json.Unmarshal([]byte(original.Turn.Run.Result.Text), &stored) != nil || stored.Reply != reply {
		t.Fatal("poster reply was shortened")
	}
	bad := makeRequest(uuid.NewString(), "1", "next poster request", []CanvasConversationTurnV1{{Role: "user", Text: "another thread"}})
	w = personalHTTP(t, s, "POST", "/runs", bad, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "CONTEXT_CONFLICT") {
		t.Fatal("another poster topic entered the frozen context", w.Code, w.Body.String())
	}
	next := makeRequest(uuid.NewString(), "1", "next poster request", []CanvasConversationTurnV1{{Role: "user", Text: instruction}, {Role: "agent", Text: reply}})
	w = personalHTTP(t, s, "POST", "/runs", next, "")
	if w.Code != 202 {
		t.Fatal("same poster topic could not continue", w.Code, w.Body.String())
	}
	peer := uuid.NewString()
	if _, err := store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'poster-peer','synthetic-unused');`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/runs/" + id, "/runs/" + id + "/events", "/node-conversations/" + c.ID} {
		w = personalHTTP(t, s, "GET", path, nil, peer)
		if w.Code == 200 || strings.Contains(w.Body.String(), instruction) || strings.Contains(w.Body.String(), reply) {
			t.Fatal("poster transcript leaked through a second read route", path, w.Code)
		}
	}
	var count int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM node_conversation_turns WHERE conversation_id=$1`, c.ID).Scan(&count); err != nil || count != 2 {
		t.Fatal("poster failed request or recovery duplicated history", count, err)
	}
}
