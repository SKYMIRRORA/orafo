package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Lifecycle is project management state, not a second project document or a Run
// state. Review and delivery phases are projected from scoped saved evidence.
type ProjectLifecycle struct {
	LeadUserID         string `json:"leadUserId,omitempty"`
	DueDate            string `json:"dueDate,omitempty"`
	TrackedBranchID    string `json:"trackedBranchId"`
	Intent             string `json:"intent"` // draft, production, revision
	Cycle              int64  `json:"cycle"`
	CycleStartedAt     string `json:"cycleStartedAt,omitempty"`
	CycleStartRevision int64  `json:"cycleStartRevision"`
	PausedAt           string `json:"pausedAt,omitempty"`
	PausedBy           string `json:"pausedBy,omitempty"`
	PauseReason        string `json:"pauseReason,omitempty"`
	ProjectRevision    int64  `json:"projectRevision"`
}

type LifecycleEvidence struct {
	ID             string `json:"id"`
	BranchID       string `json:"branchId"`
	Cycle          int64  `json:"cycle"`
	Status         string `json:"status"`
	Current        bool   `json:"current"`
	BriefID        string `json:"briefId,omitempty"`
	BriefRevision  int64  `json:"briefRevision,omitempty"`
	RoundID        string `json:"roundId,omitempty"`
	DeliveryID     string `json:"deliveryId,omitempty"`
	ManifestSHA256 string `json:"manifestSha256,omitempty"`
}

// Current means the data layer compared the immutable scope and semantic work
// basis under one database snapshot. A caller must not infer it from latest ID,
// timestamp or aggregate project revision alone.
type ProjectLifecycleFacts struct {
	Archived     bool
	Management   ProjectLifecycle
	BasisChanged bool
	Review       *LifecycleEvidence
	Delivery     *LifecycleEvidence
	Provision    *LifecycleEvidence
}

type ProjectPhase struct {
	Stage             string `json:"stage"`
	Label             string `json:"label"`
	Detail            string `json:"detail"`
	SourceKind        string `json:"sourceKind"`
	SourceID          string `json:"sourceId,omitempty"`
	Paused            bool   `json:"paused"`
	ProductionAllowed bool   `json:"productionAllowed"`
}

func ProjectPhaseFromFacts(f ProjectLifecycleFacts) ProjectPhase {
	m := f.Management
	p := ProjectPhase{Stage: "draft", Label: "草稿", Detail: "尚未记录开始制作", SourceKind: "management", Paused: m.PausedAt != "", ProductionAllowed: !f.Archived && m.PausedAt == ""}
	set := func(stage, label, detail, kind, id string) ProjectPhase {
		p.Stage, p.Label, p.Detail, p.SourceKind, p.SourceID = stage, label, detail, kind, id
		return p
	}
	if f.Archived {
		return set("archived", "已归档", "恢复后重新核对当前基线；旧文件和记录仍保留", "project", "")
	}
	current := func(e *LifecycleEvidence) bool {
		return e != nil && e.ID != "" && e.BranchID == m.TrackedBranchID && e.Cycle == m.Cycle && e.Current
	}
	// Even a real old provision cannot complete a changed Brief, a new cycle, or
	// an exploration branch. This only changes the current summary, not history.
	if f.BasisChanged {
		return set("revision", "修改中", "当前方案基线已变化；旧审核和提供记录仍保留", "basis", "")
	}
	if current(f.Provision) && f.Provision.Status == "active" && current(f.Delivery) && f.Delivery.Status == "sealed" && f.Provision.DeliveryID == f.Delivery.ID && f.Provision.ManifestSHA256 != "" && f.Provision.ManifestSHA256 == f.Delivery.ManifestSHA256 {
		return set("delivered", "已提供", "已提供，待接收确认；来源为人工站内记录", "provision", f.Provision.ID)
	}
	if current(f.Review) {
		switch f.Review.Status {
		case "changes_requested":
			return set("revision", "修改中", "当前固定审核已要求修改", "review", f.Review.ID)
		case "open":
			return set("review", "待审核", "等待指定审核人对固定版本作决定", "review", f.Review.ID)
		case "approved":
			if current(f.Delivery) && f.Delivery.Status == "sealed" && f.Delivery.RoundID == f.Review.ID {
				return set("review", "待审核", "文件已备妥，待提供；审核批准不代表已交付", "delivery", f.Delivery.ID)
			}
			return set("review", "待审核", "本轮审核已通过，待准备并固定交付文件", "review", f.Review.ID)
		}
	}
	if m.Intent == "revision" {
		return set("revision", "修改中", "已明确重新开始修改", "management", "")
	}
	if m.Intent == "production" {
		return set("production", "制作中", "已记录开始制作；生成成功不代表审核或交付完成", "management", "")
	}
	return p
}

type ProvisionInformation struct {
	Recipient  string `json:"recipient"`
	Method     string `json:"method"`
	ProvidedAt string `json:"providedAt"`
	Evidence   string `json:"evidence"`
	Confirmed  bool   `json:"confirmed"`
}

// Providing a package is an explicit human assertion. It sends nothing and
// never establishes recipient acceptance. All time strings carry an offset.
func ValidateProvisionInformation(v ProvisionInformation, now time.Time) error {
	if !v.Confirmed {
		return E("invalid_argument", "请确认这次提供已经实际发生")
	}
	if strings.TrimSpace(v.Recipient) == "" || utf8.RuneCountInString(v.Recipient) > 200 || strings.TrimSpace(v.Evidence) == "" || utf8.RuneCountInString(v.Evidence) > 2000 {
		return E("invalid_argument", "接收对象需1–200字，证据说明需1–2000字")
	}
	if v.Method != "workspace_shared" && v.Method != "provided_elsewhere" {
		return E("invalid_argument", "请明确站内共享或由操作者另行提供；本操作不发送文件")
	}
	at, err := time.Parse(time.RFC3339, v.ProvidedAt)
	if err != nil || at.After(now) {
		return E("invalid_argument", "提供时间需有明确时区，且不能晚于当前时间")
	}
	return nil
}

func ValidateProjectDueDate(date string) error {
	if date == "" {
		return nil
	}
	at, err := time.Parse("2006-01-02", date)
	if err != nil || at.Format("2006-01-02") != date {
		return E("invalid_argument", "截止日期应为有效的YYYY-MM-DD日期；它不自动调度或停止制作")
	}
	return nil
}

// ProjectWorkBasis has explicit keys so layout, candidate arrival, comments,
// approval decisions and schedule changes cannot invalidate current work by
// incrementing an unrelated project revision. Used/adopted media identities are
// fixed; editable script and speech documents are semantic work, too.
func ProjectWorkBasis(s Snapshot) Row {
	pick := func(r Row, keys ...string) Row {
		o := Row{}
		for _, k := range keys {
			if v, ok := r[k]; ok {
				o[k] = v
			}
		}
		return o
	}
	projectRows := func(rr []Row, keys ...string) []Row {
		o := make([]Row, 0, len(rr))
		for _, r := range rr {
			o = append(o, pick(r, keys...))
		}
		sort.Slice(o, func(i, j int) bool { return String(o[i], "id") < String(o[j], "id") })
		return o
	}
	// Preserve all semantic fields on these records, including caption style and
	// future media transforms; remove top-level storage/audit counters only.
	semanticRows := func(rr []Row) []Row {
		o := make([]Row, 0, len(rr))
		for _, r := range rr {
			v := Row{}
			for k, x := range r {
				switch k {
				case "revision", "createdAt", "updatedAt", "workspaceId", "projectId", "branchId", "coverageStates":
				default:
					v[k] = x
				}
			}
			o = append(o, v)
		}
		sort.Slice(o, func(i, j int) bool { return String(o[i], "id") < String(o[j], "id") })
		return o
	}
	neededTakes := map[string]bool{}
	selected := []Row{}
	for _, r := range s.Takes {
		if r["selected"] == true {
			neededTakes[String(r, "id")] = true
			selected = append(selected, pick(r, "id", "entityId", "assetId"))
		}
	}
	for _, r := range s.Clips {
		neededTakes[String(r, "takeId")] = true
	}
	used, assets := []Row{}, []Row{}
	neededAssets := map[string]bool{}
	for _, r := range s.Takes {
		if neededTakes[String(r, "id")] {
			used = append(used, pick(r, "id", "entityId", "assetId"))
			neededAssets[String(r, "assetId")] = true
		}
	}
	for _, r := range s.Assets {
		if neededAssets[String(r, "id")] {
			assets = append(assets, pick(r, "id", "sha256", "size", "mimeType", "width", "height", "durationMs"))
		}
	}
	return Row{
		"schemaVersion": 1, "branchId": s.Project.BranchID,
		"brief":         pick(s.Brief, "id", "revision"),
		"entities":      projectRows(s.Entities, "id", "type", "title", "content", "properties"),
		"selectedTakes": semanticRows(selected), "usedTakes": semanticRows(used), "assets": semanticRows(assets),
		"timeline": pick(s.Timeline, "id", "timebase", "frameRate"),
		"tracks":   projectRows(s.Tracks, "id", "timelineId", "name", "kind", "sortOrder", "muted"),
		"clips":    semanticRows(s.Clips), "captions": semanticRows(s.Captions),
		"relations": semanticRows(s.Relations), "references": semanticRows(s.ReferenceBindings), "constraints": semanticRows(s.Constraints),
		"scripts": semanticRows(s.Scripts), "speechDocuments": semanticRows(s.SpeechDocuments),
		"pronunciationDictionaries": semanticRows(s.PronunciationDictionaries),
	}
}

func ProjectWorkDigest(s Snapshot) string {
	b, _ := json.Marshal(ProjectWorkBasis(s))
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
