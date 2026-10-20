package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func personalQuoteConflict() error {
	return personalError("PERSONAL_QUOTE_CONFLICT", "原图片报价缺失或已变化，请核对后重新准备提案；没有发给供应商")
}

// Mutable decision/delivery fields are deliberately excluded. The receipt binds
// the exact original request, target and price, and survives child completion.
func personalImageQuoteToken(f personalImageFrozen) string {
	p := f.Proposal
	material := struct {
		ID, RunID, ProjectID, BranchID, TargetObjectID, Prompt, Size, Model, ChildRunID string
		TargetRevision, BriefRevision                                                   int64
		Count                                                                           int
		Quote                                                                           *QuotePreviewResult
		Configuration                                                                   string
	}{p.ID, p.RunID, p.ProjectID, p.BranchID, p.TargetObjectID, p.Prompt, p.Size, p.Model, p.ChildRunID, p.TargetRevision, f.BriefRevision, p.Count, p.Quote, f.Configuration}
	bytes, _ := json.Marshal(material)
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}

func personalImageQuoteComplete(f personalImageFrozen) bool {
	p := f.Proposal
	if p.Count != 1 || p.Model == "" || p.Quote == nil || p.Quote.Estimate || p.Quote.Version == "" || p.Quote.Credits < 1 || len(p.Quote.Lines) != 1 || !domain.ValidSHA256(p.QuoteToken) || !domain.ValidSHA256(f.Configuration) || p.TargetRevision < 1 || f.BriefRevision < 1 {
		return false
	}
	line := p.Quote.Lines[0]
	return line.SKU != "" && line.Model == p.Model && line.Calls == 1 && line.Credits == p.Quote.Credits && line.PerCall == p.Quote.Credits && p.QuoteToken == personalImageQuoteToken(f)
}

func freezePersonalImageQuote(g *gateway.Gateway, f *personalImageFrozen) error {
	if g == nil {
		return personalQuoteConflict()
	}
	quote, err := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 1, Size: f.Proposal.Size, Model: g.Image.Model}})
	if err != nil {
		return err
	}
	f.Proposal.Model = g.Image.Model
	f.Proposal.Count = 1
	f.Proposal.Quote = &quote
	f.Proposal.QuoteToken = personalImageQuoteToken(*f)
	return checkPersonalFrozenQuote(g, *f, gateway.Request{Modality: "image", Count: 1, Size: f.Proposal.Size, MaxOutputTokens: 4000})
}

// This uses the same platform quote as the ordinary image preview and the
// provider meter. It neither reserves credits nor creates another operation.
func checkPersonalFrozenQuote(g *gateway.Gateway, f personalImageFrozen, req gateway.Request) error {
	if g == nil || !personalImageQuoteComplete(f) || g.Image.Model != f.Proposal.Model || req.Modality != "image" || req.Count != 1 || req.Size != f.Proposal.Size || req.MaxOutputTokens != 4000 || req.ImageProvider != "" || req.ImageEdit != nil || req.ImageReferencePlan != nil || req.ImageReferences != nil || req.Reference != nil || len(req.ReferenceAssetIDs) != 0 || req.Speech != nil || req.Video != nil || req.Text != nil || len(req.Tools) != 0 {
		return personalQuoteConflict()
	}
	_, configuration, err := g.MethodConfiguration("image.generate")
	if err != nil || configuration != f.Configuration {
		return personalQuoteConflict()
	}
	actual, err := QuoteProvider(g, req)
	if err != nil {
		return personalQuoteConflict()
	}
	line := f.Proposal.Quote.Lines[0]
	if actual.Version != f.Proposal.Quote.Version || actual.Model != f.Proposal.Model || actual.SKU != line.SKU || actual.Credits != f.Proposal.Quote.Credits || actual.Credits != line.Credits || actual.Credits != line.PerCall {
		return personalQuoteConflict()
	}
	return nil
}

func (a *Activities) checkPersonalImageQuote(ctx context.Context, run Run, req gateway.Request) error {
	if run.PersonalImageProposalID == "" {
		return nil
	}
	p, f, err := scanPersonalProposal(a.Repo.Pool.QueryRow(ctx, `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE child_run_id=$1`, run.ID))
	if err != nil {
		return err
	}
	if p.State != "confirmed" || p.ID != run.PersonalImageProposalID || p.ChildRunID != run.ID || p.Prompt != run.Goal || p.Size != run.Size || p.ProjectID != run.Scope.ProjectID || p.BranchID != run.Scope.BranchID || !reflect.DeepEqual(run.Scope.ObjectIDs, []string{p.TargetObjectID}) {
		return personalQuoteConflict()
	}
	parent, err := a.Repo.Get(ctx, p.RunID)
	if err != nil {
		return err
	}
	if parent.Scope.WorkspaceID != run.Scope.WorkspaceID || parent.Scope.ActorID != run.Scope.ActorID {
		return personalQuoteConflict()
	}
	return checkPersonalFrozenQuote(a.Gateway, f, req)
}
