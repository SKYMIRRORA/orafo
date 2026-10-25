package harness

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// This is confirmation evidence, not a second shot-to-prop relationship.
// reference_bindings remains the sole authority for the target's prop set.
type ShotReferenceTargetFence struct {
	EntityID       string                 `json:"entityId"`
	EntityRevision int64                  `json:"entityRevision"`
	PropBindings   []ShotPropBindingFence `json:"propBindings"`
}
type ShotPropBindingFence struct {
	BindingID       string `json:"bindingId"`
	BindingRevision int64  `json:"bindingRevision"`
}

type shotPropReference struct {
	BindingID       string                `json:"bindingId"`
	BindingRevision int64                 `json:"bindingRevision"`
	EntityID        string                `json:"entityId"`
	EntityRevision  int64                 `json:"entityRevision"`
	TakeID          string                `json:"takeId"`
	TakeRevision    int64                 `json:"takeRevision"`
	AssetID         string                `json:"assetId"`
	SHA256          string                `json:"sha256"`
	Title           string                `json:"title"`
	Content         string                `json:"content"`
	SourceDigest    string                `json:"sourceDigest,omitempty"`
	AssetOrigin     *data.PropAssetOrigin `json:"assetOrigin,omitempty"`
	assetProjectID  string
}

func validateShotReferenceTarget(target *ShotReferenceTargetFence) error {
	if target == nil {
		return nil
	}
	if !personalID(target.EntityID) || target.EntityRevision < 1 || target.EntityRevision > 9007199254740991 || target.PropBindings == nil || len(target.PropBindings) > 3 {
		return referenceFenceError()
	}
	seen := map[string]bool{}
	for _, b := range target.PropBindings {
		if !personalID(b.BindingID) || b.BindingRevision < 1 || b.BindingRevision > 9007199254740991 || seen[b.BindingID] {
			return referenceFenceError()
		}
		seen[b.BindingID] = true
	}
	return nil
}

// The caller already owns the project aggregate lock. Invalid proposed/current
// image bindings are deliberately not filtered out before validation.
func shotPropReferencesTx(ctx context.Context, tx pgx.Tx, run Run) ([]shotPropReference, error) {
	// A private Story run already froze every reference fact. Validate that original
	// proof before deriving a local prop-only view; never rewrite its Run or digest.
	if run.ReferenceFence == nil && storyReferenceEnabled(run) && run.StoryMethodMedia.Source.Target.Type == "shot" {
		fence, err := storyPropReferenceFence(run)
		if err != nil {
			return nil, err
		}
		run.ReferenceFence = fence
	}
	var confirmation *ShotReferenceTargetFence
	if run.ReferenceFence != nil {
		confirmation = run.ReferenceFence.Target
	}
	if len(run.Scope.ObjectIDs) != 1 || !personalID(run.Scope.ObjectIDs[0]) {
		if confirmation != nil {
			return nil, referenceFenceError()
		}
		return nil, nil
	}
	targetID := run.Scope.ObjectIDs[0]
	var kind string
	var revision int64
	err := tx.QueryRow(ctx, `SELECT type,revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 FOR SHARE`, targetID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&kind, &revision)
	if err == pgx.ErrNoRows {
		if confirmation == nil {
			return nil, nil
		}
		return nil, referenceFenceError()
	}
	if err != nil {
		return nil, err
	}
	if kind != "shot" {
		if confirmation != nil {
			return nil, referenceFenceError()
		}
		return nil, nil
	}
	// Asset-only callers cannot disguise a selected prop as an unbound recipe
	// image. Old non-prop calls and original unknown receipt recovery keep their
	// prior contract; a new shot request must explicitly confirm the real edge.
	if run.Modality == "image" && run.ReferenceFence == nil && len(run.ReferenceAssetIDs) > 0 {
		var propAsset bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes t JOIN creative_entities e ON e.id=t.entity_id AND e.workspace_id=t.workspace_id AND e.project_id=t.project_id AND e.branch_id=t.branch_id WHERE e.type='prop' AND e.workspace_id=$1 AND e.project_id=$2 AND e.branch_id=$3 AND t.asset_id=ANY($4::uuid[]))`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.ReferenceAssetIDs).Scan(&propAsset); err != nil {
			return nil, err
		}
		if propAsset {
			return nil, referenceFenceError()
		}
	}
	if confirmation != nil && (confirmation.EntityID != targetID || confirmation.EntityRevision != revision) {
		return nil, referenceFenceError()
	}
	rows, err := tx.Query(ctx, `SELECT b.id::text,b.revision,b.source_entity_id::text,b.spec,b.source_snapshot,b.confirmed_by IS NOT NULL,COALESCE(e.type,'') FROM reference_bindings b LEFT JOIN creative_entities e ON e.id=b.source_entity_id AND e.workspace_id=b.workspace_id AND e.project_id=b.project_id AND e.branch_id=b.branch_id WHERE b.workspace_id=$1 AND b.project_id=$2 AND b.branch_id=$3 AND b.target_entity_id=$4 ORDER BY (b.spec->>'priority')::int DESC,b.id FOR SHARE OF b`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, targetID)
	if err != nil {
		return nil, err
	}
	type binding struct {
		id, source, kind string
		revision         int64
		spec             domain.ReferenceSpec
		frozen           domain.Row
		confirmed        bool
	}
	bindings := []binding{}
	for rows.Next() {
		var b binding
		var specRaw, frozenRaw []byte
		if err = rows.Scan(&b.id, &b.revision, &b.source, &specRaw, &frozenRaw, &b.confirmed, &b.kind); err != nil {
			rows.Close()
			return nil, err
		}
		if json.Unmarshal(specRaw, &b.spec) != nil || json.Unmarshal(frozenRaw, &b.frozen) != nil {
			rows.Close()
			return nil, referenceFenceError()
		}
		if b.spec.Role != "object" || b.spec.Polarity != "include" || b.spec.Status == "removed" || b.spec.Status == "rejected" {
			continue
		}
		// A deleted source cannot make an already saved object edge disappear.
		if b.kind == "" {
			rows.Close()
			return nil, referenceFenceError()
		}
		if b.kind == "prop" || domain.String(b.frozen, "type") == "prop" {
			bindings = append(bindings, b)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(bindings) > 3 || run.Modality == "image" && len(bindings) > 0 && confirmation == nil {
		return nil, referenceFenceError()
	}
	if confirmation != nil {
		if len(confirmation.PropBindings) != len(bindings) {
			return nil, referenceFenceError()
		}
		actual := map[string]int64{}
		for _, b := range bindings {
			actual[b.id] = b.revision
		}
		for _, b := range confirmation.PropBindings {
			if actual[b.BindingID] != b.BindingRevision {
				return nil, referenceFenceError()
			}
		}
	}
	out := make([]shotPropReference, 0, len(bindings))
	sources, assets := map[string]bool{}, map[string]bool{}
	for _, b := range bindings {
		spec := b.spec
		frozen := b.frozen
		asset := domain.DecodeRow(frozen["asset"])
		if !b.confirmed || spec.SourceEntityID != b.source || spec.TargetEntityID != targetID || spec.Status != "confirmed" || spec.VersionPolicy != "fixed" || spec.Range.Kind != "whole" || spec.DetailPin != nil || spec.CharacterPackagePin != nil || !personalID(spec.TakeID) || sources[b.source] {
			return nil, referenceFenceError()
		}
		p := shotPropReference{BindingID: b.id, BindingRevision: b.revision, EntityID: b.source, TakeID: spec.TakeID}
		var selected bool
		var status, mime, assetProject string
		var size int64
		var width, height int
		var properties []byte
		// The child aggregate is already locked. Do not wait on a foreign
		// original before the verifier takes its parent/source NOWAIT locks.
		err = tx.QueryRow(ctx, `SELECT e.revision,e.title,e.content,t.revision,t.asset_id::text,t.selected,t.status,a.sha256,a.mime_type,a.size,a.width,a.height,e.properties,a.project_id::text FROM creative_entities e JOIN takes t ON t.entity_id=e.id AND t.workspace_id=e.workspace_id AND t.project_id=e.project_id AND t.branch_id=e.branch_id JOIN assets a ON a.id=t.asset_id AND a.workspace_id=e.workspace_id WHERE e.id=$1 AND e.type='prop' AND e.workspace_id=$2 AND e.project_id=$3 AND e.branch_id=$4 AND t.id=$5 FOR SHARE OF e,t`, p.EntityID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, p.TakeID).Scan(&p.EntityRevision, &p.Title, &p.Content, &p.TakeRevision, &p.AssetID, &selected, &status, &p.SHA256, &mime, &size, &width, &height, &properties, &assetProject)
		if err != nil {
			return nil, referenceFenceError()
		}
		if assetProject == run.Scope.ProjectID {
			err = tx.QueryRow(ctx, `SELECT sha256,mime_type,size,width,height FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, p.AssetID, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&p.SHA256, &mime, &size, &width, &height)
			if err != nil {
				return nil, referenceFenceError()
			}
			p.SourceDigest, err = lockShotPropNovelSources(ctx, tx, run.Scope, properties)
		} else {
			var verified data.VerifiedPropAsset
			verified, err = data.VerifyPropAssetOrigin(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, run.Scope.ProjectID, run.Scope.BranchID, p.EntityID, p.TakeID, p.AssetID, true)
			if err == nil && (verified.Origin == nil || !domain.ValidSHA256(verified.SourceDigest) || domain.String(verified.Asset, "project_id") != assetProject || domain.String(verified.Asset, "id") != p.AssetID || !strings.EqualFold(domain.String(verified.Asset, "sha256"), p.SHA256) || domain.String(verified.Asset, "mime_type") != mime || int64(domain.Number(verified.Asset, "size")) != size || int(domain.Number(verified.Asset, "width")) != width || int(domain.Number(verified.Asset, "height")) != height) {
				err = referenceFenceError()
			}
			p.SourceDigest = verified.SourceDigest
			p.AssetOrigin = verified.Origin
			p.assetProjectID = assetProject
		}
		if err != nil {
			return nil, referenceFenceError()
		}
		if !selected || status != "accepted" || spec.SourceRevision != p.EntityRevision || domain.String(frozen, "entityId") != p.EntityID || domain.String(frozen, "type") != "prop" || int64(domain.Number(frozen, "entityRevision")) != p.EntityRevision || domain.String(frozen, "takeId") != p.TakeID || int64(domain.Number(frozen, "takeRevision")) != p.TakeRevision || domain.String(asset, "id") != p.AssetID || !domain.ValidSHA256(p.SHA256) || !strings.EqualFold(domain.String(asset, "sha256"), p.SHA256) || domain.String(asset, "mimeType") != mime || int64(domain.Number(asset, "size")) != size || int(domain.Number(asset, "width")) != width || int(domain.Number(asset, "height")) != height || mime != "image/png" && mime != "image/jpeg" || size < 1 || size > 10_000_000 || width <= 14 || height <= 14 || int64(width)*int64(height) > 36_000_000 || assets[p.AssetID] {
			return nil, referenceFenceError()
		}
		if run.Modality == "image" {
			found := false
			for _, r := range run.ReferenceFence.References {
				if r.SourceVersion.BindingID == p.BindingID {
					v := r.SourceVersion
					if found || r.EntityID != p.EntityID || r.TakeID != p.TakeID || r.AssetID != p.AssetID || v.BindingRevision != p.BindingRevision || v.EntityRevision != p.EntityRevision || v.TakeRevision != p.TakeRevision || !strings.EqualFold(v.SHA256, p.SHA256) || v.LegacyBoardItemID != "" {
						return nil, referenceFenceError()
					}
					found = true
				}
			}
			if !found {
				return nil, referenceFenceError()
			}
		}
		sources[p.EntityID], assets[p.AssetID] = true, true
		out = append(out, p)
	}
	return out, nil
}

func lockShotPropNovelSources(ctx context.Context, tx pgx.Tx, scope Scope, properties []byte) (string, error) {
	var row domain.Row
	if json.Unmarshal(properties, &row) != nil {
		return "", referenceFenceError()
	}
	raw, present := row["novelCanonSources"]
	if !present {
		return "", nil
	}
	sources, err := domain.ParseNovelPropSources(raw)
	if err != nil {
		return "", referenceFenceError()
	}
	// The array is a history. The final explicit association per original
	// script scope is current; an earlier association never blocks a relink.
	active := map[string]domain.NovelPropSource{}
	for _, source := range sources {
		if source.Scope.ProjectID == scope.ProjectID && source.Scope.BranchID == scope.BranchID {
			active[string(marshal(source.Scope))] = source
		}
	}
	if len(sources) > 0 && len(active) == 0 {
		return "", referenceFenceError()
	}
	pins := map[string]int64{}
	semantic := []domain.Row{}
	for _, source := range active {
		if source.Scope.ProjectID != scope.ProjectID || source.Scope.BranchID != scope.BranchID || len(source.BasisRevisions) != 3 {
			return "", referenceFenceError()
		}
		var scriptKind string
		if err := tx.QueryRow(ctx, `SELECT type FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 FOR SHARE`, source.Scope.ScriptID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&scriptKind); err != nil || scriptKind != "script" && scriptKind != "text" {
			return "", referenceFenceError()
		}
		for id, revision := range source.BasisRevisions {
			if old := pins[id]; old != 0 && old != revision {
				return "", referenceFenceError()
			}
			pins[id] = revision
		}
		semantic = append(semantic, domain.Row{"sourceHash": source.SourceHash, "chapterRevision": source.ChapterRevision, "canonHash": source.CanonHash, "canonEntityId": source.CanonEntityID, "evidence": source.Evidence})
	}
	ids := make([]string, 0, len(pins))
	for id := range pins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var revision int64
		if err := tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='note' FOR SHARE`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&revision); err != nil || revision != pins[id] {
			return "", referenceFenceError()
		}
	}
	if len(semantic) == 0 {
		return "", nil
	}
	sort.Slice(semantic, func(i, j int) bool { return domain.RenderDigest(semantic[i]) < domain.RenderDigest(semantic[j]) })
	return domain.RenderDigest(semantic), nil
}

func addFilmPropMaterial(material domain.Row, props []shotPropReference) {
	if len(props) == 0 {
		return
	}
	rows := make([]domain.Row, 0, len(props))
	for _, p := range props {
		row := domain.Row{"entityId": p.EntityID, "entityType": "prop", "title": p.Title, "content": p.Content, "sha256": p.SHA256}
		if p.SourceDigest != "" {
			row["sourceDigest"] = p.SourceDigest
		}
		rows = append(rows, row)
	}
	material["propReferences"] = rows
}

// A prop control is consumed only by the actual multi-image request, or by a
// typed video whose reviewed fixed first frame already freezes this prop.
// It never becomes a legacy identity input or a text-only approximation.
func shotPropReferenceConsumed(run Run, row domain.Row, spec domain.ReferenceSpec) bool {
	if spec.Role != "object" || spec.VersionPolicy != "fixed" || spec.Status != "confirmed" || spec.Polarity != "include" || spec.Range.Kind != "whole" || len(run.Scope.ObjectIDs) != 1 || spec.TargetEntityID != run.Scope.ObjectIDs[0] {
		return false
	}
	source := domain.DecodeRow(row["source"])
	asset := domain.DecodeRow(source["asset"])
	if domain.String(source, "type") != "prop" || domain.String(source, "entityId") != spec.SourceEntityID || domain.String(source, "takeId") != spec.TakeID {
		return false
	}
	bindingID, revision := domain.String(row, "bindingId"), int64(domain.Number(row, "revision"))
	if run.Modality == "image" && run.ReferenceFence != nil && run.ReferenceFence.Target != nil && run.ReferenceFence.Target.EntityID == spec.TargetEntityID {
		confirmed := false
		for _, b := range run.ReferenceFence.Target.PropBindings {
			if b.BindingID == bindingID && b.BindingRevision == revision {
				confirmed = true
			}
		}
		if !confirmed {
			return false
		}
		for i, r := range run.ReferenceFence.References {
			v := r.SourceVersion
			if i < len(run.ReferenceAssetIDs) && run.ReferenceAssetIDs[i] == r.AssetID && v.BindingID == bindingID && v.BindingRevision == revision && r.EntityID == spec.SourceEntityID && r.TakeID == spec.TakeID && r.AssetID == domain.String(asset, "id") && v.EntityRevision == int64(domain.Number(source, "entityRevision")) && v.TakeRevision == int64(domain.Number(source, "takeRevision")) && strings.EqualFold(v.SHA256, domain.String(asset, "sha256")) {
				return true
			}
		}
	}
	if run.Modality == "video" && run.FilmContinuity != nil && run.FilmContinuity.Policy == "video.from-to" && run.FilmContinuity.TargetID == spec.TargetEntityID && len(run.ReferenceInputs) == 1 && run.ReferenceInputs[0].Role == "firstFrame" && run.ReferenceInputs[0].SourceEntityID == spec.TargetEntityID {
		for _, p := range run.FilmContinuity.PropReferences {
			if p.BindingID == bindingID && p.BindingRevision == revision && p.EntityID == spec.SourceEntityID && p.TakeID == spec.TakeID && p.AssetID == domain.String(asset, "id") && p.EntityRevision == int64(domain.Number(source, "entityRevision")) && p.TakeRevision == int64(domain.Number(source, "takeRevision")) && p.SHA256 == domain.String(asset, "sha256") {
				return true
			}
		}
	}
	return false
}

func projectReferenceConsumed(run Run, row domain.Row, spec domain.ReferenceSpec) bool {
	if run.Modality != "image" || run.ReferenceFence == nil || spec.TargetEntityID != "" || !strings.HasPrefix(spec.Name, "项目参考 · ") || spec.Role != "object" || spec.VersionPolicy != "fixed" || spec.Status != "confirmed" || spec.Polarity != "include" || spec.Range.Kind != "whole" {
		return false
	}
	source := domain.DecodeRow(row["source"])
	asset := domain.DecodeRow(source["asset"])
	if domain.String(source, "entityId") != spec.SourceEntityID || int64(domain.Number(source, "entityRevision")) != spec.SourceRevision || domain.String(source, "takeId") != spec.TakeID || domain.Number(source, "takeRevision") < 1 {
		return false
	}
	for i, r := range run.ReferenceFence.References {
		v := r.SourceVersion
		if i < len(run.ReferenceAssetIDs) && run.ReferenceAssetIDs[i] == r.AssetID && v.BindingID == domain.String(row, "bindingId") && v.BindingRevision == int64(domain.Number(row, "revision")) && r.EntityID == spec.SourceEntityID && r.TakeID == spec.TakeID && r.AssetID == domain.String(asset, "id") && strings.EqualFold(v.SHA256, domain.String(asset, "sha256")) {
			return true
		}
	}
	return false
}

// Video's existing reference preflight checks the Brief before Run admission.
// Resolve the actual typed first-frame evidence for that check, then resolve it
// again under the committing transaction. This preview grants no execution.
func (r *Repository) previewFilmReferenceContext(ctx context.Context, run *Run) error {
	if run.Modality != "video" || len(run.ReferenceInputs) == 0 {
		return nil
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = projectAuthoringAuthority(ctx, tx, run.Scope); err != nil {
		return err
	}
	if err = validateBranch(ctx, tx, run.Scope, true); err != nil {
		return err
	}
	if err = freezeFilmContinuityTx(ctx, tx, run); err != nil {
		return err
	}
	if err = checkFilmPropDispatchTx(ctx, tx, *run); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) previewVideoPropContext(ctx context.Context, scope Scope, brief *domain.BriefInputSnapshot, model string) (*Run, error) {
	if len(scope.ObjectIDs) != 1 {
		return nil, nil
	}
	var selection *ReferenceInputSelection
	for _, row := range brief.References {
		var spec domain.ReferenceSpec
		if json.Unmarshal(marshal(row["spec"]), &spec) != nil || !fixedWholeFirstFrame(spec) || spec.SourceEntityID != scope.ObjectIDs[0] {
			continue
		}
		if selection != nil {
			return nil, nil
		} // Never choose between two frames implicitly.
		selection = &ReferenceInputSelection{BindingID: domain.String(row, "bindingId"), ExpectedRevision: int64(domain.Number(row, "revision"))}
	}
	if selection == nil {
		return nil, nil
	}
	pinned, err := r.PinReferenceInputs(ctx, scope, []ReferenceInputSelection{*selection}, "video", model)
	if err != nil {
		return nil, err
	}
	run := &Run{Scope: scope, Modality: "video", ReferenceModel: model, ReferenceInputs: pinned}
	if err = r.previewFilmReferenceContext(ctx, run); err != nil {
		return nil, err
	}
	if run.FilmContinuity == nil {
		return nil, nil
	}
	return run, nil
}

// The final local check follows Meter waits, before Gateway.Generate. It never
// handles an already dispatched/unknown attempt, which retains its original ID.
func checkFilmPropDispatchTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.FilmContinuity == nil {
		return nil
	}
	if run.Modality == "video" {
		if len(run.ReferenceInputs) != 1 {
			return referenceFenceError()
		}
		ref := run.ReferenceInputs[0]
		var revision int64
		var specRaw, frozenRaw []byte
		var confirmed bool
		if err := tx.QueryRow(ctx, `SELECT revision,spec,source_snapshot,confirmed_by IS NOT NULL FROM reference_bindings WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND source_entity_id=$5 AND (target_entity_id=$5 OR target_entity_id IS NULL) FOR SHARE`, ref.BindingID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.FilmContinuity.TargetID).Scan(&revision, &specRaw, &frozenRaw, &confirmed); err != nil {
			return referenceFenceError()
		}
		var spec domain.ReferenceSpec
		var frozen domain.Row
		if json.Unmarshal(specRaw, &spec) != nil || json.Unmarshal(frozenRaw, &frozen) != nil {
			return referenceFenceError()
		}
		asset := domain.DecodeRow(frozen["asset"])
		if !confirmed || revision != ref.BindingRevision || ref.Role != "firstFrame" || ref.VersionPolicy != "fixed" || spec.Role != "firstFrame" || spec.VersionPolicy != "fixed" || spec.Status != "confirmed" || spec.Polarity != "include" || spec.Range.Kind != "whole" || spec.SourceEntityID != ref.SourceEntityID || spec.SourceEntityID != run.FilmContinuity.TargetID || spec.TargetEntityID != "" && spec.TargetEntityID != run.FilmContinuity.TargetID || spec.TakeID != ref.TakeID || spec.SourceRevision != ref.SourceEntityRevision || domain.String(frozen, "entityId") != ref.SourceEntityID || int64(domain.Number(frozen, "entityRevision")) != ref.SourceEntityRevision || domain.String(frozen, "takeId") != ref.TakeID || int64(domain.Number(frozen, "takeRevision")) != ref.TakeRevision || domain.String(asset, "id") != ref.AssetID || domain.String(asset, "sha256") != ref.SHA256 {
			return referenceFenceError()
		}
	}
	copy := run
	if err := freezeFilmContinuityTx(ctx, tx, &copy); err != nil {
		return err
	}
	if string(marshal(copy.FilmContinuity)) != string(marshal(run.FilmContinuity)) {
		return referenceFenceError()
	}
	return nil
}

// This compatibility view uses only the already frozen private Story proof. The
// ordinary Run path still requires the user's explicit ReferenceFence. Current
// PG rows may verify the view but must never fill a missing frozen identity.
func storyPropReferenceFence(run Run) (*ReferenceFence, error) {
	if err := validateStoryMethodMediaRun(run); err != nil {
		return nil, err
	}
	source := run.StoryMethodMedia.Source
	fence := &ReferenceFence{References: []ProjectReferenceFence{}, Target: &ShotReferenceTargetFence{EntityID: source.Target.ID, EntityRevision: source.Target.Revision, PropBindings: []ShotPropBindingFence{}}}
	assets := []string{}
	for _, ref := range source.ReferenceSet.Images {
		image := ref.Image
		if image.SourceEntityType != "prop" {
			continue
		}
		fence.Target.PropBindings = append(fence.Target.PropBindings, ShotPropBindingFence{BindingID: image.BindingID, BindingRevision: image.BindingRevision})
		fence.References = append(fence.References, ProjectReferenceFence{EntityID: image.SourceEntityID, TakeID: image.TakeID, AssetID: image.AssetID, SourceVersion: ReferenceSourceVersion{EntityRevision: image.SourceEntityRevision, TakeRevision: image.TakeRevision, SHA256: image.SHA256, BindingID: image.BindingID, BindingRevision: image.BindingRevision}})
		assets = append(assets, image.AssetID)
	}
	// These asset IDs are validation inputs, never assigned back to the Run.
	if err := validateReferenceFence(CreateRunRequest{Modality: run.Modality, ReferenceAssetIDs: assets, ReferenceFence: fence}); err != nil {
		return nil, err
	}
	return fence, nil
}
