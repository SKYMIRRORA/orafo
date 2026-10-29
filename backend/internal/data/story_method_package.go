package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Read an already fixed and human-approved original Delivery. It is never a
// substitute for the original render, binding, review or physical file checks.
func StoryMethodDeliveryProofTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, parent string, source domain.StoryMethodSourceSnapshotV1, v domain.StoryMethodDeliverySelectionV1) (out domain.StoryMethodDeliveryProofV1, err error) {
	if e := v.Validate(); e != nil {
		return out, e
	}
	out = domain.StoryMethodDeliveryProofV1{SchemaVersion: 1, Identity: domain.FilmIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch}, Selection: v, Files: []domain.DeliveryFile{}}
	var editGroup string
	if e := tx.QueryRow(ctx, `SELECT id::text FROM story_method_groups WHERE invocation_id=$1 AND stage_key='sound-edit' AND state='accepted' AND accepted_result_id IS NOT NULL`, parent).Scan(&editGroup); e != nil {
		return out, e
	}
	edit, e := CheckStoryMethodEditTx(ctx, tx, p, project, branch, parent, editGroup, source)
	if e != nil {
		return out, e
	}
	if !edit.Ready {
		return out, storyActionConflict("当前剪辑已变化，请先核对本片声音、使用和字幕")
	}
	out.Editing = edit
	d, e := one(ctx, tx, "delivery_revisions", v.DeliveryID, project, false)
	if e != nil {
		return out, e
	}
	pack, e := one(ctx, tx, "delivery_packages", v.PackageID, project, false)
	if e != nil {
		return out, e
	}
	if domain.String(d, "branch_id") != branch || domain.String(pack, "branch_id") != branch || domain.String(pack, "delivery_revision_id") != v.DeliveryID {
		return out, storyActionConflict("交付包不属于本次固定版本和方案")
	}
	body := domain.String(pack, "manifest_json")
	var manifest domain.Row
	if json.Unmarshal([]byte(body), &manifest) != nil || Hash(body) != domain.String(pack, "manifest_sha256") || domain.String(manifest, "kind") != "orafo-fixed-delivery" || domain.String(manifest, "deliveryRevisionId") != v.DeliveryID || domain.String(manifest, "branchId") != branch || !sameTextRevisionJSON(marshalJSON(manifest["files"]), marshalJSON(d["files"])) {
		return out, storyActionConflict("原交付清单与完整包证明不一致")
	}
	out.DeliveryManifestSHA256 = Hash(body)
	brief, e := deliveryBrief(ctx, tx, project, branch)
	if e != nil {
		return out, e
	}
	out.BriefID = domain.String(d, "brief_id")
	out.BriefRevision = int64(domain.Number(d, "brief_revision"))
	if out.BriefID != domain.String(brief, "id") || out.BriefRevision != int64(domain.Number(brief, "revision")) {
		return out, storyActionConflict("简报已改变，原包仍保留但不能当作当前方法完成")
	}
	round, e := one(ctx, tx, "review_rounds", domain.String(d, "round_id"), project, false)
	if e != nil {
		return out, e
	}
	if domain.String(round, "purpose") != "project" || domain.String(round, "status") != "approved" {
		return out, storyActionConflict("原固定交付尚未获指定作者审核")
	}
	// Pin the real full semantic seal command, not a fifty-row recent-history guess.
	var canonical, hash string
	var resultRaw []byte
	e = tx.QueryRow(ctx, `SELECT id::text,delivery_request_json,request_hash,result FROM commands WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND type='delivery.seal' AND payload->>'id'=$4 AND undone_by IS NULL`, p.WorkspaceID, project, branch, v.PackageID).Scan(&out.SealCommandID, &canonical, &hash, &resultRaw)
	if e != nil {
		return out, e
	}
	var seal domain.Command
	var result domain.Result
	if json.Unmarshal([]byte(canonical), &seal) != nil || seal.Validate() != nil || Hash(canonical) != hash || seal.CommandID != out.SealCommandID || seal.Type != "delivery.seal" || seal.WorkspaceID != p.WorkspaceID || seal.ProjectID != project || seal.BranchID != branch || json.Unmarshal(resultRaw, &result) != nil || result.CommandID != seal.CommandID || result.BranchID != branch || result.EventID < 1 || result.BranchHeadRevision < 1 || result.Replayed {
		return out, storyActionConflict("原成包回执无法完整核验")
	}
	out.SealRequestHash = hash
	found := false
	for _, c := range result.Changes {
		if c.ResourceType == "deliveryPackage" && c.ResourceID == v.PackageID && c.Before == nil && domain.String(c.After, "manifest_sha256") == out.DeliveryManifestSHA256 {
			found = true
		}
	}
	if !found {
		return out, storyActionConflict("原成包回执没有这份实际清单")
	}
	render, frozen, e := deliveryRender(ctx, tx, project, branch, v.RenderID)
	if e != nil {
		return out, e
	}
	version, pin, renderScope, output, e := storyFixedRender(render, frozen)
	if e != nil {
		return out, e
	}
	if output.ProgramDurationTick != edit.DurationTick || renderScope.TimelineID != edit.TimelineID {
		return out, storyActionConflict("成片不是当前已确认的时间线与完整时长")
	}
	out.RenderVersion = version
	out.RenderPlanDigest = pin
	out.RenderSnapshotDigest = renderScope.SnapshotDigest
	out.Output = output
	current, e := snapshot(ctx, tx, project, branch)
	if e != nil {
		return out, e
	}
	if e = storyFixedEditMatches(current, frozen, source, edit); e != nil {
		return out, e
	}
	files := deliveryFiles(d["files"])
	kinds := map[string]int{}
	for _, f := range files {
		if !domain.ValidProjectRecipeID(f.AssetID) || !domain.ValidSHA256(f.SHA256) || f.Size < 1 {
			return out, storyActionConflict("交付文件缺少实际字节身份")
		}
		if f.Kind != "notes" && (f.RenderID != v.RenderID || f.AudioRenderID != "") {
			return out, storyActionConflict("所有本片文件必须来自同一次固定成片")
		}
		a, e := one(ctx, tx, "assets", f.AssetID, project, false)
		if e != nil {
			return out, e
		}
		if domain.String(a, "sha256") != f.SHA256 || int64(domain.Number(a, "size")) != f.Size || domain.String(a, "mime_type") != f.MIMEType {
			return out, storyActionConflict("固定文件当前身份与原包不一致")
		}
		if f.Kind == "video" && f.AssetID != domain.String(render, "asset_id") {
			return out, storyActionConflict("视频文件不是原渲染实际产物")
		}
		if f.Kind == "video" {
			proof := asRow(asRow(render["report"])["output"])
			if domain.String(proof, "sha256") != f.SHA256 || int64(domain.Number(proof, "size")) != f.Size || f.Width != output.Width || f.Height != output.Height {
				return out, storyActionConflict("实际视频文件与原执行报告不一致")
			}
		}
		if f.Kind == "subtitles" && (len(frozen.Captions) == 0 || DeliverySRT(f.Captions) != DeliverySRT(frozen.Captions) || f.SHA256 != Hash(DeliverySRT(frozen.Captions))) {
			return out, storyActionConflict("字幕必须完整来自同一固定成片")
		}
		if f.Kind == "cover" && !deliveryCoverMatchesSnapshot(a, frozen) {
			return out, storyActionConflict("封面不是这次固定作品的明确原图")
		}
		if f.Kind == "source-project" {
			_, summary, e := projectDeliveryUseSource(ctx, tx, p, project, frozen)
			if e != nil {
				return out, e
			}
			if f.Source == nil || !sameTextRevisionJSON(marshalJSON(summary), marshalJSON(*f.Source)) {
				return out, storyActionConflict("源工程不是同一成片的完整可编辑原件")
			}
		}
		kinds[f.Kind]++
		out.Files = append(out.Files, f)
	}
	for _, required := range []string{"video", "cover", "source-project"} {
		if kinds[required] != 1 {
			return out, storyActionConflict("方法结果包需要明确的一份视频、封面与可编辑源工程")
		}
	}
	if edit.Sound == "voice" && kinds["subtitles"] != 1 {
		return out, storyActionConflict("有旁白的结果包还需要同一成片的完整字幕")
	}
	graph, _, e := fixedDeliveryUseGraph(ctx, tx, project, branch, d)
	if e != nil {
		return out, e
	}
	use, e := deliveryUseContext(d["use_context"])
	if e != nil {
		return out, e
	}
	check, _, e := evaluateDeliveryUse(ctx, tx, p, project, branch, v.DeliveryID, graph, use, "download", false)
	if e != nil {
		return out, e
	}
	if e = requireDeliveryUse(check); e != nil {
		return out, e
	}
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}

func storyFixedEditMatches(current, frozen domain.Snapshot, source domain.StoryMethodSourceSnapshotV1, edit domain.StoryMethodEditCheckV1) error {
	clean := func(r domain.Row) domain.Row {
		out := domain.Row{}
		for k, v := range r {
			if k != "createdAt" && k != "updatedAt" && k != "coverageStates" {
				out[k] = v
			}
		}
		return out
	}
	equal := func(a, b domain.Row) bool { return sameTextRevisionJSON(marshalJSON(clean(a)), marshalJSON(clean(b))) }
	if !equal(current.Timeline, frozen.Timeline) {
		return storyActionConflict("固定成片时间线已不是当前版本")
	}
	pool := func(s domain.Snapshot, kind string) []domain.Row {
		switch kind {
		case "entity":
			return s.Entities
		case "take":
			return s.Takes
		case "asset":
			return s.Assets
		case "track":
			return s.Tracks
		case "clip":
			return s.Clips
		case "caption":
			return s.Captions
		case "transcript":
			return s.Transcripts
		case "speechDocument":
			return s.SpeechDocuments
		case "scriptDocument":
			return s.Scripts
		}
		return nil
	}
	refs := append(append([]domain.FilmResourceVersionV1{}, edit.Resources...), source.ReadResources...)
	for _, ref := range refs {
		if ref.ResourceType == "timeline" {
			continue
		}
		var a, b domain.Row
		for _, r := range pool(current, ref.ResourceType) {
			if domain.String(r, "id") == ref.ResourceID {
				a = r
			}
		}
		for _, r := range pool(frozen, ref.ResourceType) {
			if domain.String(r, "id") == ref.ResourceID {
				b = r
			}
		}
		if a == nil || b == nil || !equal(a, b) {
			return storyActionConflict("固定成片的原稿、素材、声音或字幕与当前确认内容不一致")
		}
	}
	for _, pair := range [][2][]domain.Row{{current.Clips, frozen.Clips}, {current.Captions, frozen.Captions}} {
		if len(pair[0]) != len(pair[1]) {
			return storyActionConflict("固定作品缺少或多出当前片段或字幕")
		}
	}
	return nil
}
