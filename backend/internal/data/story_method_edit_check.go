package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
	"strings"
)

// The caller has locked the parent then project and proved the current source
// lineage and the first four human gates. No new plan/Run/command is created.
func CheckStoryMethodEditTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, parent, group string, source domain.StoryMethodSourceSnapshotV1) (domain.StoryMethodEditCheckV1, error) {
	out := domain.StoryMethodEditCheckV1{SchemaVersion: 1, Identity: domain.FilmIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch}, InvocationID: parent, Resources: []domain.FilmResourceVersionV1{}, Blockers: []string{}}
	finish := func() (domain.StoryMethodEditCheckV1, error) {
		out.Ready = len(out.Blockers) == 0
		out.Digest = Hash(string(marshalJSON(out)))
		return out, nil
	}
	block := func(s string) {
		for _, v := range out.Blockers {
			if v == s {
				return
			}
		}
		out.Blockers = append(out.Blockers, s)
	}
	var raw []byte
	var audio string
	e := tx.QueryRow(ctx, `SELECT i.input->>'sound',c.item_id::text,COALESCE(c.audio_entity_id::text,''),c.selection FROM story_method_invocations i JOIN story_method_edit_contexts c ON c.invocation_id=i.invocation_id WHERE i.invocation_id=$1`, parent).Scan(&out.Sound, &out.ItemID, &audio, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		block("请明确选择本片时间线并完成声音与剪辑")
		return finish()
	}
	if e != nil {
		return out, e
	}
	var selection domain.StoryMethodEditContextV1
	if json.Unmarshal(raw, &selection) != nil {
		return out, storyActionConflict("原剪辑位置无法核对")
	}
	out.TimelineID = selection.Timeline.ID
	projectRow, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	x := &commandTx{ctx: ctx, tx: tx, p: p, project: projectRow, c: domain.Command{ProjectID: project, BranchID: branch, WorkspaceID: p.WorkspaceID, ExpectedRevisions: map[string]int64{}}, film: newFilmExecution("story-edit-check")}
	if e = storyEditContextReads(x, selection, false); e != nil {
		return out, e
	}
	var unresolved bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations WHERE invocation_id=$1 AND state IN('prepared','running','unknown'))`, parent).Scan(&unresolved); e != nil {
		return out, e
	}
	if unresolved {
		block("本方法还有原操作待核对，不能确认整片")
	}
	var itemReady bool
	if e = tx.QueryRow(ctx, `SELECT i.state='waiting_input' OR (i.state='accepted' AND g.state='accepted' AND g.accepted_result_id IS NOT NULL) FROM story_method_items i JOIN story_method_groups g ON g.id=i.group_id WHERE i.id=$1 AND i.group_id=$2 AND i.invocation_id=$3`, out.ItemID, group, parent).Scan(&itemReady); e != nil {
		return out, e
	}
	if !itemReady {
		block("请先核对本阶段原候选或失败任务，再确认完整剪辑")
	}
	clips, e := rows(ctx, tx, `SELECT to_jsonb(c) FROM clips c WHERE project_id=$1 AND branch_id=$2 AND timeline_id=$3 ORDER BY start_tick,id`, project, branch, selection.Timeline.ID)
	if e != nil {
		return out, e
	}
	visual := []domain.Row{}
	voice := []domain.Row{}
	for _, clip := range clips {
		if domain.String(clip, "kind") != "media" {
			block("本片时间线含未核对的非媒体片段")
			continue
		}
		switch domain.String(clip, "track_id") {
		case selection.VideoTrack.ID:
			visual = append(visual, clip)
		case selection.AudioTrack.ID:
			voice = append(voice, clip)
		default:
			block("时间线含未纳入本片核对的其他轨道片段")
		}
		x.film.read("clip", clip)
	}
	if len(visual) != len(source.OrderedShots) || len(visual) == 0 {
		block("所有已确认镜头都需要按原稿顺序进入时间线")
	}
	for i, clip := range visual {
		if i >= len(source.OrderedShots) {
			break
		}
		shot := source.OrderedShots[i]
		if domain.String(clip, "entity_id") != shot.Entity.ID || int64(domain.Number(clip, "timebase")) != 1000 || int64(domain.Number(clip, "start_tick")) != out.DurationTick || domain.Number(clip, "duration_tick") <= 0 {
			block("镜头顺序、时间范围或衔接尚未完整核对")
		}
		if e = storyAcceptedShotTake(x, parent, shot.Entity.ID, domain.String(clip, "take_id")); e != nil {
			return out, e
		}
		if e = storyCheckClipSource(x, clip); e != nil {
			return out, e
		}
		out.DurationTick = int64(domain.Number(clip, "start_tick")) + int64(domain.Number(clip, "duration_tick"))
	}
	if out.Sound == "silent" {
		// Silent admission stays explicit. A current voice track cannot be silently
		// dropped because the original input opted out of narration.
		if len(voice) != 0 {
			block("本次选择无旁白，但时间线仍有声音片段，请明确核对")
		}
	} else if out.Sound == "voice" {
		if len(voice) != 1 {
			block("请将本片已试听的完整声音拼接放入时间线")
		} else {
			clip := voice[0]
			a := domain.StoryMethodActionIdentityV1{InvocationID: parent, GroupID: group, ItemID: out.ItemID}
			if domain.String(clip, "entity_id") != audio {
				return out, storyActionConflict("当前声音不是本方法明确声音对象")
			}
			if e = storyAcceptedSoundTake(x, a, domain.String(clip, "take_id"), "speech-assembly", "", ""); e != nil {
				return out, e
			}
			if e = storyCheckClipSource(x, clip); e != nil {
				return out, e
			}
			rate := asRow(clip["playback_rate"])
			if domain.Number(clip, "start_tick") != 0 || domain.Number(clip, "source_in_tick") != 0 || domain.Number(clip, "duration_tick") != float64(out.DurationTick) || domain.Number(clip, "timebase") != 1000 || domain.Number(clip, "source_timebase") != 1000 || domain.Number(rate, "numerator") != domain.Number(rate, "denominator") || domain.Number(clip, "volume") <= 0 {
				block("完整旁白与画面时长尚未对齐，或旁白仍被静音")
			}
			if e = storyCheckCurrentAssembly(x, parent, clip); e != nil {
				return out, e
			}
			if e = storyCheckEditCaptions(x, clip, block); e != nil {
				return out, e
			}
		}
	} else {
		return out, storyActionConflict("原声音路线无效")
	}
	for _, v := range x.film.reads {
		out.Resources = append(out.Resources, v)
	}
	sort.Slice(out.Resources, func(i, j int) bool {
		return out.Resources[i].ResourceType+out.Resources[i].ResourceID < out.Resources[j].ResourceType+out.Resources[j].ResourceID
	})
	return finish()
}

func storyCheckClipSource(x *commandTx, clip domain.Row) error {
	take, e := x.load("take", domain.String(clip, "take_id"), false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	if domain.String(take, "entity_id") != domain.String(clip, "entity_id") {
		return storyActionConflict("片段与实际素材目标不一致")
	}
	if strings.HasPrefix(domain.String(asset, "mime_type"), "image/") {
		return nil
	}
	start, end, e := storyClipSourceMS(clip)
	if e != nil {
		return e
	}
	if start.Sign() < 0 || end.Cmp(newRatInt(int64(domain.Number(asset, "duration_ms")))) > 0 {
		return storyActionConflict("片段越出实际素材范围")
	}
	return nil
}

func storyCheckCurrentAssembly(x *commandTx, parent string, clip domain.Row) error {
	take, e := x.load("take", domain.String(clip, "take_id"), false)
	if e != nil {
		return e
	}
	runID := domain.String(asRow(asRow(take["provenance"])["storyMethod"]), "runId")
	var raw []byte
	if e = x.tx.QueryRow(x.ctx, `SELECT data FROM runtime_runs WHERE id=$1 AND data->'productionDomain'->>'invocationId'=$2 AND state='succeeded'`, runID, parent).Scan(&raw); e != nil {
		return e
	}
	var run struct {
		StoryMethodSound struct {
			Source domain.StoryMethodSoundSourceV1 `json:"source"`
		} `json:"storyMethodSound"`
	}
	if json.Unmarshal(raw, &run) != nil {
		return storyActionConflict("原拼接文稿无法读取")
	}
	f := run.StoryMethodSound.Source
	row, e := filmRow(x.ctx, x.tx, "speech_documents", f.Document.ID, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	doc, e := decodeSpeech(row)
	if e != nil {
		return e
	}
	if domain.String(row, "entity_id") != f.Document.EntityID || int64(domain.Number(row, "revision")) != f.Document.Revision || !sameTextRevisionJSON(marshalJSON(doc), marshalJSON(f.Document.Document)) {
		return storyActionConflict("声音稿或逐句采用已变化，原拼接不能代替当前声音")
	}
	x.film.read("speechDocument", row)
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	if domain.Number(clip, "duration_tick") != domain.Number(asset, "duration_ms") {
		return storyActionConflict("完整声音拼接没有完整放入作品")
	}
	return nil
}
