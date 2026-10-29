package harness

import (
	"context"
	"orafo/internal/domain"
	"orafo/internal/webread"
	"os"
)

const WebReadTaskQueue = "orafo-web-read-v1"
const WebReadExecuteQueue = "orafo-web-read-execute-v1"
const WebReadWorkflowName = "orafo.web-read.v1"

type WebReadRequestV1 struct {
	ID        string   `json:"id"`
	SessionID string   `json:"sessionId"`
	ProjectID string   `json:"projectId"`
	BranchID  string   `json:"branchId"`
	URLs      []string `json:"urls"`
}
type WebReadBindingV1 struct {
	SchemaVersion int      `json:"schemaVersion"`
	OperationID   string   `json:"operationId"`
	Profile       string   `json:"profile"`
	PolicyVersion string   `json:"policyVersion"`
	ProfileDigest string   `json:"profileDigest"`
	URLs          []string `json:"urls"`
}
type WebReadResourceV1 struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	SHA256    string `json:"sha256"`
	Size      int    `json:"size"`
	URL       string `json:"url"`
}
type WebReadPageV1 struct {
	webread.PageMetadata
	Text string `json:"text"`
}
type WebReadDetailV1 struct {
	RunID             string              `json:"runId"`
	OperationID       string              `json:"operationId"`
	Profile           string              `json:"profile"`
	PolicyVersion     string              `json:"policyVersion"`
	ProfileDigest     string              `json:"profileDigest"`
	State             string              `json:"state"`
	ErrorCode         string              `json:"errorCode,omitempty"`
	DispatchCount     int                 `json:"dispatchCount"`
	TerminationProven bool                `json:"terminationProven"`
	Trust             string              `json:"trust"`
	URLs              []string            `json:"urls"`
	Pages             []WebReadPageV1     `json:"pages"`
	Resources         []WebReadResourceV1 `json:"resources"`
}

func ValidateWebReadRequestV1(in WebReadRequestV1) error {
	if !personalID(in.ID) || !personalID(in.SessionID) || !personalID(in.ProjectID) || !personalID(in.BranchID) {
		return sandboxError("WEB_READ_INPUT_INVALID", "请提交原任务与固定工程、分支和公开地址")
	}
	if _, e := webread.Validate(webread.Request{OperationID: in.ID, URLs: in.URLs}); e != nil {
		return sandboxError("WEB_READ_INPUT_INVALID", "仅接受1到4个明确HTTPS公开地址；不接受凭据、查询参数或片段")
	}
	return nil
}

type WebReadRuntime struct {
	Repo          *Repository
	Client        webread.Client
	ProfileDigest string
}

func NewWebReadRuntimeFromEnv(repo *Repository) (*WebReadRuntime, error) {
	base := os.Getenv("ORAFO_WEB_READ_URL")
	configured := false
	for _, key := range []string{"ORAFO_WEB_READ_URL", "ORAFO_WEB_READ_TOKEN", "ORAFO_WEB_READ_PROFILE_DIGEST", "ORAFO_WEB_READ_CA_FILE", "ORAFO_WEB_READ_CERT_FILE", "ORAFO_WEB_READ_KEY_FILE"} {
		if os.Getenv(key) != "" {
			configured = true
		}
	}
	if !configured {
		return nil, nil
	}
	for _, key := range []string{"ORAFO_WEB_READ_URL", "ORAFO_WEB_READ_TOKEN", "ORAFO_WEB_READ_PROFILE_DIGEST", "ORAFO_WEB_READ_CA_FILE", "ORAFO_WEB_READ_CERT_FILE", "ORAFO_WEB_READ_KEY_FILE"} {
		if os.Getenv(key) == "" {
			return nil, sandboxError("WEB_READ_CONFIGURATION_INVALID", "独立浏览配置不完整，未启动替代环境")
		}
	}
	digest := os.Getenv("ORAFO_WEB_READ_PROFILE_DIGEST")
	if !domain.ValidSHA256(digest) {
		return nil, sandboxError("WEB_READ_CONFIGURATION_INVALID", "浏览环境摘要缺失")
	}
	client, e := webread.NewHTTPClient(base, os.Getenv("ORAFO_WEB_READ_TOKEN"), os.Getenv("ORAFO_WEB_READ_CA_FILE"), os.Getenv("ORAFO_WEB_READ_CERT_FILE"), os.Getenv("ORAFO_WEB_READ_KEY_FILE"))
	if e != nil {
		return nil, e
	}
	return &WebReadRuntime{Repo: repo, Client: client, ProfileDigest: digest}, nil
}
func (w *WebReadRuntime) Available() bool {
	return w != nil && w.Repo != nil && w.Client != nil && domain.ValidSHA256(w.ProfileDigest)
}
func (w *WebReadRuntime) observation(ctx context.Context, id, state, code string, proof bool) error {
	_, e := w.Repo.Pool.Exec(ctx, `UPDATE sandbox_web_reads SET state=$2,error_code=$3,termination_proven=$4,updated_at=clock_timestamp() WHERE run_id=$1 AND state<>'succeeded'`, id, state, code, proof)
	return e
}
