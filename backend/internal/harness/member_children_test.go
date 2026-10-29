package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
)

func memberChildParent(t *testing.T, a *Activities, store *data.Store, p data.Principal, scope Scope, target, goal string, tools []string) (PersonalConversation, Run, creativeteam.Ref) {
	t.Helper()
	ctx := context.Background()
	d := creativeTeamTestDefinition("episode_writer", "CHILD_PARENT_FROZEN_MEMBER")
	d.ConversationPolicy = &creativeteam.ConversationPolicy{ToolIDs: tools, MaxSteps: 3}
	ref := creativeTeamTestPublish(t, store, p, d, 0, 0)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	private := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, private, uuid.NewString(), "成员子任务撤权专项", "episode_writer")
	if err != nil {
		t.Fatal(err)
	}
	parent, _, err := a.Repo.CreatePersonalTurn(ctx, private, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: goal, ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, UseMemories: boolPointer(false)})
	if err != nil {
		t.Fatal(err)
	}
	parent, err = a.Repo.Transition(ctx, parent.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	return c, parent, ref
}

func memberChildRevoke(a *Activities, store *data.Store, p data.Principal, ref creativeteam.Ref, kind string) func() error {
	return func() error {
		if kind == "developer" {
			a.DramaDeveloperAuthorize = func(context.Context, string, string, string) error {
				return personalError("AUTH_REVOKED", "fixture developer revoked")
			}
			return nil
		}
		_, err := store.ActCreativeTeamDocument(context.Background(), p, creativeteam.DefinitionKind, ref.ID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1})
		return err
	}
}

// The ordinary project authorization is deliberately left intact: this would
// have passed the old final-image guard that forgot the member parent.
func TestMemberChildPGImageInFlightRevocationDoesNotPublish(t *testing.T) {
	for _, revoke := range []string{"config", "developer"} {
		t.Run(revoke, func(t *testing.T) {
			a, store, p, project, _ := productionFixture(t)
			ctx := context.Background()
			if _, err := store.Pool.Exec(ctx, `UPDATE briefs SET aspect_ratio='1:1' WHERE project_id=$1`, project.ID); err != nil {
				t.Fatal(err)
			}
			target := uuid.NewString()
			_, err := store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: marshal(map[string]any{"id": target, "type": "design", "title": "成员图像候选", "content": "森林"})})
			if err != nil {
				t.Fatal(err)
			}
			scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID}
			c, parent, ref := memberChildParent(t, a, store, p, scope, target, "为当前卡生成一张图片", []string{"image_propose"})
			var picture bytes.Buffer
			if err = png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1024, 1024))); err != nil {
				t.Fatal(err)
			}
			var calls, published atomic.Int32
			var revokeNow func() error
			revokeError := make(chan error, 1)
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				revokeError <- revokeNow()
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(picture.Bytes())}}})
			}))
			defer mock.Close()
			a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: mock.URL + "/v1/images/generations", Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}, Client: mock.Client()}
			originalSink := a.Sink
			a.Sink = func(c context.Context, run Run, op string, artifact gateway.Artifact) (string, error) {
				published.Add(1)
				return originalSink(c, run, op, artifact)
			}
			proposal, err := a.proposePersonalImage(ctx, parent, "member-image-call", "一片清晨森林")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = a.Repo.Transition(ctx, parent.ID, Succeeded, ""); err != nil {
				t.Fatal(err)
			}
			service := personalTestService(t, a, p)
			service.SetDramaDeveloperAuthorize(func(*http.Request) error { return nil })
			response := personalHTTP(t, service, "POST", "/personal/conversations/"+c.ID+"/proposals/"+proposal.ID+"/confirm", map[string]any{"messageId": uuid.NewString(), "expectedRevision": proposal.Revision, "quoteToken": proposal.QuoteToken}, "")
			if response.Code != http.StatusOK {
				t.Fatal(response.Code, response.Body.String())
			}
			child, err := a.Repo.Transition(ctx, proposal.ChildRunID, Running, "")
			if err != nil {
				t.Fatal(err)
			}
			revokeNow = memberChildRevoke(a, store, p, ref, revoke)
			result, err := a.ExecuteStep(ctx, StepInput{RunID: child.ID, Step: 1})
			if err != nil || result.Outcome != "blocked" || calls.Load() != 1 || published.Load() != 0 {
				t.Fatal("in-flight member image escaped final gate", err, result, calls.Load(), published.Load())
			}
			if err = <-revokeError; err != nil {
				t.Fatal(err)
			}
			if err = a.Authorize(ctx, scope.WorkspaceID, scope.ActorID, scope.ProjectID); err != nil {
				t.Fatal("positive control: ordinary project must remain authorized", err)
			}
			var takes int
			if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, project.ID).Scan(&takes); err != nil || takes != 0 {
				t.Fatal("revoked child registered a candidate", err, takes)
			}
			attempt, err := a.Repo.Attempt(ctx, child.ID+"-step-0001")
			if err != nil || attempt.Status != "dispatching" {
				t.Fatal("original image dispatch identity was not retained", err, attempt.Status)
			}
			spooled, err := a.loadSpool(attempt.OperationID)
			if err != nil || len(spooled.Artifacts) != 1 || !bytes.Equal(spooled.Artifacts[0].Data, picture.Bytes()) {
				t.Fatal("original received image bytes were not retained", err, len(spooled.Artifacts))
			}
			recovered, err := a.ExecuteStep(ctx, StepInput{RunID: child.ID, Step: 1})
			if err != nil || recovered.Outcome != "blocked" || calls.Load() != 1 || published.Load() != 0 {
				t.Fatal("original image recovery resent or published after revocation", err, recovered, calls.Load(), published.Load())
			}
			// Explicit old-path emulator, only inside this disposable schema:
			// bypassing the member guard while retaining the old project-only
			// Sink really registers a candidate. The fixed activity above did not.
			control, err := originalSink(ctx, child, child.ID+"-unguarded-control", gateway.Artifact{Name: "unguarded-control.png", MIME: "image/png", Data: picture.Bytes()})
			if err != nil || !strings.HasPrefix(control, "take:") {
				t.Fatal("old project-only publication control did not reproduce the gap", err, control)
			}
			if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, project.ID).Scan(&takes); err != nil || takes != 1 {
				t.Fatal("old project-only control did not register exactly one isolated candidate", err, takes)
			}
			t.Log("fixed original activity and recovery: 0 publications; explicit old project-only Sink emulator: 1 isolated candidate")
		})
	}
}

type memberChildSandboxClient struct {
	*sandboxFixtureClient
	gets          int
	afterStart    func() error
	callbackError error
}

func (f *memberChildSandboxClient) Start(ctx context.Context, request sandbox.Request) (sandbox.Operation, error) {
	op, err := f.sandboxFixtureClient.Start(ctx, request)
	if f.afterStart != nil {
		f.callbackError = f.afterStart()
	}
	return op, err
}
func (f *memberChildSandboxClient) Get(ctx context.Context, id string) (sandbox.Operation, error) {
	f.gets++
	return f.sandboxFixtureClient.Get(ctx, id)
}

func TestMemberChildPGSandboxRevocationAndOriginalRecovery(t *testing.T) {
	for _, stage := range []string{"before_start", "after_result", "unknown_recovery"} {
		for _, revoke := range []string{"config", "developer"} {
			t.Run(stage+"/"+revoke, func(t *testing.T) {
				a, supplier, in, scope := sandboxDBFixture(t)
				ctx := context.Background()
				store := &data.Store{Pool: a.Repo.Pool}
				p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
				_, parent, ref := memberChildParent(t, a, store, p, scope, "", "检查当前项目素材的格式、尺寸和时长", []string{"sandbox_inspect", "sandbox_report_read"})
				call := gateway.ToolCall{ID: "member-inspect-call", Type: "function"}
				call.Function.Name, call.Function.Arguments = "sandbox_inspect", string(marshal(map[string]any{"assetIds": in.AssetIDs}))
				value, err := a.personalSandboxInspect(ctx, parent, call)
				if err != nil {
					t.Fatal(err)
				}
				childID := value.(map[string]any)["runId"].(string)
				child, err := a.Repo.Transition(ctx, childID, Running, "")
				if err != nil {
					t.Fatal(err)
				}
				mock := &memberChildSandboxClient{sandboxFixtureClient: supplier}
				a.SandboxClient = mock
				revokeNow := memberChildRevoke(a, store, p, ref, revoke)
				switch stage {
				case "before_start":
					if err = revokeNow(); err != nil {
						t.Fatal(err)
					}
				case "after_result":
					mock.afterStart = revokeNow
				case "unknown_recovery":
					supplier.lost = true
					first, err := a.SandboxStep(ctx, childID)
					if err != nil || first.Outcome != "requires_input" || supplier.starts != 1 {
						t.Fatal("lost original was not retained", err, first, supplier.starts)
					}
					if err = revokeNow(); err != nil {
						t.Fatal(err)
					}
				}
				result, err := a.SandboxStep(ctx, childID)
				if err != nil || result.Outcome != "requires_input" {
					t.Fatal("member sandbox revocation did not produce bounded stop", err, result)
				}
				if mock.callbackError != nil {
					t.Fatal(mock.callbackError)
				}
				if err = a.Authorize(ctx, scope.WorkspaceID, scope.ActorID, scope.ProjectID); err != nil {
					t.Fatal("positive control: original project should remain authorized", err)
				}
				var artifacts, dispatch int
				if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_artifacts WHERE run_id=$1`, childID).Scan(&artifacts); err != nil || artifacts != 0 {
					t.Fatal("revoked sandbox published report", err, artifacts)
				}
				if err = a.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count FROM sandbox_inspections WHERE run_id=$1`, childID).Scan(&dispatch); err != nil {
					t.Fatal(err)
				}
				if stage == "before_start" && (supplier.starts != 0 || mock.gets != 0 || dispatch != 0 || !strings.Contains(result.Reason, "MEMBER_ACCESS_REVOKED")) {
					t.Fatal("unstarted child was sent or not recorded as no-send", supplier.starts, mock.gets, dispatch, result)
				}
				if stage == "after_result" && (supplier.starts != 1 || dispatch != 1) {
					t.Fatal("result case did not reach original supplier", supplier.starts, dispatch)
				}
				if stage == "unknown_recovery" && (supplier.starts != 1 || mock.gets != 1 || dispatch != 1) {
					t.Fatal("unknown recovery resent instead of original GET", supplier.starts, mock.gets, dispatch)
				}
				service := personalTestService(t, a, p)
				service.SetDramaDeveloperAuthorize(func(*http.Request) error { return personalError("AUTH_REVOKED", "fixture read revoked") })
				response := personalHTTP(t, service, "GET", "/runs/"+child.ID+"/sandbox", nil, "")
				if response.Code != http.StatusForbidden {
					t.Fatal("revoked member child readable", response.Code, response.Body.String())
				}
			})
		}
	}
}
