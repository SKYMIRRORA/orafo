package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

type BriefLoader func(context.Context, Scope) (domain.BriefInputSnapshot, error)
type BriefTxLoader func(context.Context, pgx.Tx, Scope) (domain.BriefInputSnapshot, error)

func (r *Repository) SetBriefLoader(load BriefLoader)     { r.LoadBrief = load; r.LoadBriefTx = nil }
func (r *Repository) SetBriefLoaderTx(load BriefTxLoader) { r.LoadBriefTx = load }
func (s *Service) SetBriefLoader(load BriefLoader)        { s.Repo.SetBriefLoader(load) }
func (s *Service) SetBriefLoaderTx(load BriefTxLoader)    { s.Repo.SetBriefLoaderTx(load) }
func (r *Repository) freezeBrief(ctx context.Context, scope Scope) (*domain.BriefInputSnapshot, error) {
	if r.LoadBrief == nil {
		return nil, nil
	}
	snapshot, e := r.LoadBrief(ctx, scope)
	if e != nil {
		return nil, e
	}
	return &snapshot, nil
}

// Project only renderable context. Never alter the frozen reference evidence or
// revision fences, and never find source boundaries by splitting arbitrary text.
func briefTextForRun(run Run) (string, error) {
	if run.Brief == nil {
		return "", nil
	}
	projection := map[string]string{}
	for _, row := range run.Brief.References {
		var spec domain.ReferenceSpec
		if json.Unmarshal(marshal(row["spec"]), &spec) != nil || !fixedWholeFirstFrame(spec) {
			continue
		}
		id := domain.String(row, "bindingId")
		if run.Modality == "video" && referenceConsumed(run, row) {
			projection[id] = "summary"
		} else if (run.Modality == "text" || run.Modality == "image" || run.Modality == "speech") && !referenceSelected(run, id) {
			projection[id] = "omit"
		}
	}
	if len(projection) == 0 {
		return run.Brief.Text, nil
	}
	if len(run.Brief.TextSections) == 0 {
		// TTS never sends Messages or Brief.Text to the provider. Existing frozen
		// speech Runs remain recoverable without rewriting their historical input.
		if run.Modality == "speech" {
			return run.Brief.Text, nil
		}
		return "", &RuntimeError{"BRIEF_PROJECTION_UNAVAILABLE", "旧简报没有完整来源分段，不能猜测删除旧首帧正文；请明确核对新输入"}
	}
	original, rendered := []string{}, []string{}
	seen := map[string]bool{}
	summaries := map[string]bool{}
	for _, section := range run.Brief.TextSections {
		original = append(original, section.Text)
		if action, ok := projection[section.BindingID]; ok && section.Kind == "reference" {
			seen[section.BindingID] = true
			if action == "summary" && section.ReferenceSummary != "" {
				rendered = append(rendered, section.ReferenceSummary)
				summaries[section.BindingID] = true
			}
			continue
		}
		rendered = append(rendered, section.Text)
	}
	if strings.Join(original, "\n") != run.Brief.Text || len(seen) != len(projection) {
		return "", &RuntimeError{"BRIEF_PROJECTION_INVALID", "简报来源分段不完整或与冻结正文不符；没有发送"}
	}
	for id, action := range projection {
		if action == "summary" && !summaries[id] {
			return "", &RuntimeError{"BRIEF_PROJECTION_INVALID", "固定首帧缺少输入来源元信息；没有发送"}
		}
	}
	return strings.Join(rendered, "\n"), nil
}

func fixedWholeFirstFrame(spec domain.ReferenceSpec) bool {
	return spec.Role == "firstFrame" && spec.VersionPolicy == "fixed" && spec.Status == "confirmed" && spec.Polarity == "include" && spec.Range.Kind == "whole"
}
func referenceSelected(run Run, id string) bool {
	for _, ref := range run.ReferenceInputs {
		if ref.BindingID == id {
			return true
		}
	}
	return false
}

func (r *Repository) checkBrief(ctx context.Context, run Run) error {
	return checkBriefWithLoader(ctx, run, r.LoadBrief)
}
func (r *Repository) checkBriefTx(ctx context.Context, tx pgx.Tx, run Run) error {
	loadTx := r.LoadBriefTx
	if loadTx == nil {
		return r.checkBrief(ctx, run)
	}
	return checkBriefWithLoader(ctx, run, func(c context.Context, scope Scope) (domain.BriefInputSnapshot, error) {
		return loadTx(c, tx, scope)
	})
}
func checkBriefWithLoader(ctx context.Context, run Run, load BriefLoader) error {
	if run.Brief == nil {
		return nil
	}
	if !run.Brief.Ready {
		return &RuntimeError{"BRIEF_INPUT_REQUIRED", "冻结的需求缺少必需事实或来源，请先完善需求并修订任务"}
	}
	for _, reference := range run.Brief.References {
		var spec domain.ReferenceSpec
		if e := json.Unmarshal(marshal(reference["spec"]), &spec); e != nil {
			return &RuntimeError{"CONTROL_UNSUPPORTED", "参考控制格式无效；bindingId=" + domain.String(reference, "bindingId")}
		}
		// A shot's fixed video frame remains attached after video adoption. It is
		// not an instruction to feed an image to later text/image/TTS Runs.
		// Explicit selections must still satisfy the modality's real contract.
		nonVideo := run.Modality == "text" || run.Modality == "image" || run.Modality == "speech"
		if nonVideo && fixedWholeFirstFrame(spec) && !referenceSelected(run, domain.String(reference, "bindingId")) {
			continue
		}
		if referenceConsumed(run, reference) {
			continue
		}
		if spec.Role != "text" || (spec.Range.Kind != "whole" && spec.Range.Kind != "text") || run.Modality == "speech" {
			return &RuntimeError{"CONTROL_UNSUPPORTED", "当前制作方式无法消费参考控制，未降级为文字说明；bindingId=" + domain.String(reference, "bindingId")}
		}
	}
	if load == nil {
		return &RuntimeError{"BRIEF_LOADER_UNAVAILABLE", "当前执行器无法核对已冻结的需求版本"}
	}
	current, e := load(ctx, run.Scope)
	if e != nil {
		return e
	}
	unchanged := reflect.DeepEqual(current.Revisions, run.Brief.Revisions)
	if len(run.ReferenceInputs) > 0 {
		unchanged = ReferenceBriefDigest(current) == run.ExpectedBriefDigest && ReferenceBriefDigest(*run.Brief) == run.ExpectedBriefDigest
	}
	if !current.Ready || !unchanged {
		return &RuntimeError{"BRIEF_REVISION_CONFLICT", "项目需求或参考已变化，旧解释不会继续执行；请核对并修订任务"}
	}
	return nil
}
