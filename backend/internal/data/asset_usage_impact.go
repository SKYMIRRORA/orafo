package data

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/big"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type usageImpactCursor struct {
	Schema    int    `json:"schema"`
	Version   string `json:"version"`
	Workspace string `json:"workspace"`
	Anchor    string `json:"anchor"`
	SHA       string `json:"sha"`
	Size      int64  `json:"size"`
	Limit     int    `json:"limit"`
	Offset    int    `json:"offset"`
	Digest    string `json:"digest"`
}

func usageImpactEncode(v usageImpactCursor) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}
func usageImpactDecode(raw string) (usageImpactCursor, error) {
	var v usageImpactCursor
	if len(raw) == 0 || len(raw) > 4096 {
		return v, domain.E("invalid_argument", "使用清单翻页标识无效")
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || !utf8.Valid(b) {
		return v, domain.E("invalid_argument", "使用清单翻页标识无效")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&v); err != nil {
		return v, domain.E("invalid_argument", "使用清单翻页标识无效")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return v, domain.E("invalid_argument", "使用清单翻页标识无效")
	}
	canonical, _ := json.Marshal(v)
	if !bytes.Equal(canonical, b) {
		return v, domain.E("invalid_argument", "使用清单翻页编码无效")
	}
	return v, nil
}

type usageImpactRecord struct {
	ID             string `json:"id"`
	Workspace      string `json:"workspace_id"`
	Project        string `json:"project_id"`
	Branch         string `json:"branch_id"`
	Revision       int64  `json:"revision"`
	Asset          string `json:"asset_id"`
	Entity         string `json:"entity_id"`
	Take           string `json:"take_id"`
	Title          string `json:"title"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Kind           string `json:"kind"`
	Selected       bool   `json:"selected"`
	Status         string `json:"status"`
	Hidden         bool   `json:"hidden"`
	Locked         bool   `json:"locked"`
	Timeline       string `json:"timeline_id"`
	Track          string `json:"track_id"`
	Start          int64  `json:"start_tick"`
	Duration       int64  `json:"duration_tick"`
	SourceIn       int64  `json:"source_in_tick"`
	Timebase       int64  `json:"timebase"`
	SourceTimebase int64  `json:"source_timebase"`
	Rate           struct {
		Numerator   int64 `json:"numerator"`
		Denominator int64 `json:"denominator"`
	} `json:"playback_rate"`
	Properties     json.RawMessage `json:"properties"`
	Spec           json.RawMessage `json:"spec"`
	Source         json.RawMessage `json:"source"`
	SourceSnapshot json.RawMessage `json:"source_snapshot"`
	SourceEntity   string          `json:"source_entity_id"`
	TargetEntity   *string         `json:"target_entity_id"`
}

type usageImpactJoined struct {
	Row           usageImpactRecord `json:"row"`
	Entity        usageImpactRecord `json:"entity"`
	Take          usageImpactRecord `json:"take"`
	Track         usageImpactRecord `json:"track"`
	Timeline      usageImpactRecord `json:"timeline"`
	Target        usageImpactRecord `json:"target"`
	SelectedCount int               `json:"selectedCount"`
}

type usageImpactScan struct {
	ctx              context.Context
	tx               pgx.Tx
	p                Principal
	out              *domain.AssetUsageImpactResult
	digest           hash.Hash
	assets           map[string]domain.AssetUsageImpactAsset
	projects         map[string]domain.AssetUsageImpactProject
	foreignAssets    map[string]bool
	branches         map[string]domain.AssetUsageImpactBranch
	branchProjects   map[string]string
	remainingRecords int
	remainingBytes   int64
	offset           int
	limit            int
}

func (s *usageImpactScan) partial(reason string) {
	s.out.Coverage.Complete = false
	for _, existing := range s.out.Coverage.Reasons {
		if existing == reason {
			return
		}
	}
	s.out.Coverage.Reasons = append(s.out.Coverage.Reasons, reason)
}

// The database hashes every selected raw JSON record before optional omission.
// Oversized records therefore expire old cursors without crossing the byte cap
// into Go memory. No raw record or hash preimage is exposed to the caller.
func (s *usageImpactScan) records(kind, query string, args []any, cap int, visit func(json.RawMessage) error) error {
	part := domain.AssetUsageImpactCoveragePart{Kind: kind}
	if err := s.tx.QueryRow(s.ctx, "SELECT count(*) FROM ("+query+") impact_count", args...).Scan(&part.Eligible); err != nil {
		return err
	}
	fmt.Fprintf(s.digest, "%s/eligible/%d\n", kind, part.Eligible)
	if cap < 0 {
		cap = 0
	}
	if part.Eligible > cap {
		part.LimitReached = true
		s.partial(kind + "_limit")
	}
	if s.remainingBytes <= 0 {
		cap = 0
		part.LimitReached = part.Eligible > 0
		if part.LimitReached {
			s.partial("byte_limit")
		}
	}
	if cap == 0 {
		s.out.Coverage.Parts = append(s.out.Coverage.Parts, part)
		return nil
	}
	// query is a fixed source constant with deterministic ordering; arguments
	// never become SQL syntax. Per-record SQL byte/hash projection is bounded.
	full := fmt.Sprintf("SELECT octet_length(r::text),encode(sha256(convert_to(r::text,'UTF8')),'hex'),CASE WHEN octet_length(r::text)<=%d THEN r ELSE NULL END FROM (%s LIMIT %d) impact_rows", min(s.remainingBytes, s.out.Limits.RecordBytes), query, cap)
	rows, err := s.tx.Query(s.ctx, full, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if s.remainingBytes <= 0 {
			part.LimitReached = true
			s.partial("byte_limit")
			break
		}
		if err = s.ctx.Err(); err != nil {
			return err
		}
		var size int64
		var sum string
		var raw []byte
		if err = rows.Scan(&size, &sum, &raw); err != nil {
			return err
		}
		part.Scanned++
		fmt.Fprintf(s.digest, "%s/%d/%s\n", kind, size, sum)
		if size > s.remainingBytes || size > s.out.Limits.RecordBytes || len(raw) == 0 {
			part.Invalid++
			s.partial("record_too_large")
			used := min(size, max(s.remainingBytes, 0))
			s.remainingBytes -= used
			s.out.Coverage.ScannedBytes += used
			continue
		}
		s.remainingBytes -= size
		s.out.Coverage.ScannedBytes += size
		previous := s.out.Counts.Items
		err = visit(raw)
		part.Matched += s.out.Counts.Items - previous
		if err != nil {
			if errors.Is(err, errUsageImpactInvalid) {
				part.Invalid++
				s.partial("invalid_" + kind)
				continue
			}
			return err
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if part.Scanned < part.Eligible {
		part.LimitReached = true
		s.partial(kind + "_limit")
	}
	s.out.Coverage.Parts = append(s.out.Coverage.Parts, part)
	return nil
}

var errUsageImpactInvalid = errors.New("invalid saved usage record")

func (s *usageImpactScan) emit(item domain.AssetUsageImpactItem) {
	s.out.Counts.Items++
	switch item.Category {
	case "location":
		s.out.Counts.Locations++
	case "dependency":
		s.out.Counts.Dependencies++
	default:
		s.out.Counts.Inventory++
	}
	// Include the exact projection as well as raw record bytes in the digest.
	b, _ := json.Marshal(item)
	s.digest.Write(b)
	if s.out.Counts.Items > s.offset && len(s.out.Items) < s.limit {
		s.out.Items = append(s.out.Items, item)
	}
}

func (s *usageImpactScan) base(kind, category string, r usageImpactRecord, assetID string, e, t usageImpactRecord) (domain.AssetUsageImpactItem, bool, error) {
	a, matched := s.assets[assetID]
	if !matched {
		return domain.AssetUsageImpactItem{}, false, nil
	}
	project, ok := s.projects[r.Project]
	branch, bok := s.branches[r.Branch]
	if !ok || !bok || s.branchProjects[r.Branch] != r.Project || r.Workspace != s.p.WorkspaceID || a.ProjectID != r.Project && !s.foreignAssets[r.Project+":"+a.ID] || !domain.ValidID(r.ID) || r.Revision < 1 {
		return domain.AssetUsageImpactItem{}, false, errUsageImpactInvalid
	}
	item := domain.AssetUsageImpactItem{Key: kind + ":" + r.ID, Kind: kind, Category: category, ResourceID: r.ID, Revision: r.Revision, Asset: a, Project: project, Branch: &branch, VersionPolicy: "fixed", Status: "saved"}
	if e.ID != "" {
		if e.Workspace != r.Workspace || e.Project != r.Project || e.Branch != r.Branch || !domain.ValidID(e.ID) || e.Revision < 1 {
			return item, false, errUsageImpactInvalid
		}
		item.Entity = &domain.AssetUsageImpactEntity{ID: e.ID, Title: e.Title, Revision: e.Revision}
	}
	if t.ID != "" {
		if t.Workspace != r.Workspace || t.Project != r.Project || t.Branch != r.Branch || t.Entity != e.ID || t.Asset != assetID || !domain.ValidID(t.ID) || t.Revision < 1 {
			return item, false, errUsageImpactInvalid
		}
		item.Take = &domain.AssetUsageImpactTake{ID: t.ID, Revision: t.Revision, Selected: t.Selected, Status: t.Status}
	}
	return item, true, nil
}

func usageImpactJoins(row string) string {
	return ` LEFT JOIN creative_entities e ON e.id=` + row + `.entity_id AND e.workspace_id=` + row + `.workspace_id AND e.project_id=` + row + `.project_id AND e.branch_id=` + row + `.branch_id`
}

func (s *usageImpactScan) relations(projectIDs []string) error {
	args := []any{s.p.WorkspaceID, projectIDs}
	where := ` WHERE r.workspace_id=$1 AND r.project_id=ANY($2::uuid[])`
	ordered := ` ORDER BY r.project_id,r.branch_id,r.id`
	queries := []struct{ kind, sql string }{
		{"clip", `SELECT jsonb_build_object('row',to_jsonb(r),'entity',to_jsonb(e),'take',to_jsonb(t),'track',to_jsonb(k),'timeline',to_jsonb(l)) r FROM clips r` + usageImpactJoins("r") + ` LEFT JOIN takes t ON t.id=r.take_id AND t.workspace_id=r.workspace_id AND t.project_id=r.project_id AND t.branch_id=r.branch_id LEFT JOIN tracks k ON k.id=r.track_id AND k.workspace_id=r.workspace_id AND k.project_id=r.project_id AND k.branch_id=r.branch_id LEFT JOIN timelines l ON l.id=r.timeline_id AND l.workspace_id=r.workspace_id AND l.project_id=r.project_id AND l.branch_id=r.branch_id` + where + ordered},
		{"board", `SELECT jsonb_build_object('row',to_jsonb(r),'entity',to_jsonb(e),'take',to_jsonb(t),'selectedCount',(SELECT count(*) FROM takes q WHERE q.entity_id=r.entity_id AND q.branch_id=r.branch_id AND q.project_id=r.project_id AND q.workspace_id=r.workspace_id AND q.selected)) r FROM board_items r` + usageImpactJoins("r") + ` LEFT JOIN LATERAL (SELECT * FROM takes q WHERE q.entity_id=r.entity_id AND q.project_id=r.project_id AND q.branch_id=r.branch_id AND q.workspace_id=r.workspace_id AND q.selected ORDER BY q.id LIMIT 1) t ON true` + where + ordered},
		{"layer", `SELECT jsonb_build_object('row',to_jsonb(r)) r FROM creative_entities r` + where + ` AND r.type IN ('design','panel')` + ordered},
		{"binding", `SELECT jsonb_build_object('row',to_jsonb(r),'entity',to_jsonb(e),'take',to_jsonb(t),'target',to_jsonb(target),'selectedCount',(SELECT count(*) FROM takes q WHERE q.entity_id=r.source_entity_id AND q.branch_id=r.branch_id AND q.project_id=r.project_id AND q.workspace_id=r.workspace_id AND q.selected)) r FROM reference_bindings r LEFT JOIN creative_entities e ON e.id=r.source_entity_id AND e.project_id=r.project_id AND e.branch_id=r.branch_id AND e.workspace_id=r.workspace_id LEFT JOIN creative_entities target ON target.id=r.target_entity_id AND target.workspace_id=r.workspace_id AND target.project_id=r.project_id AND target.branch_id=r.branch_id LEFT JOIN LATERAL (SELECT * FROM takes q WHERE q.entity_id=r.source_entity_id AND q.project_id=r.project_id AND q.branch_id=r.branch_id AND q.workspace_id=r.workspace_id AND ((r.spec->>'versionPolicy'='fixed' AND q.id::text=r.spec->>'takeId') OR (r.spec->>'versionPolicy'='current' AND q.selected)) ORDER BY q.id LIMIT 1) t ON true` + where + ordered},
		{"transcript", `SELECT jsonb_build_object('row',jsonb_build_object('id',r.id,'workspace_id',r.workspace_id,'project_id',r.project_id,'branch_id',r.branch_id,'revision',r.revision,'source',r.source),'entity',to_jsonb(e),'take',to_jsonb(t)) r FROM transcripts r LEFT JOIN takes t ON t.id::text=r.source->>'takeId' AND t.workspace_id=r.workspace_id AND t.project_id=r.project_id AND t.branch_id=r.branch_id LEFT JOIN creative_entities e ON e.id::text=r.source->>'entityId' AND e.workspace_id=r.workspace_id AND e.project_id=r.project_id AND e.branch_id=r.branch_id` + where + ordered},
		// Candidate inventory is scanned last so it cannot consume the entire
		// relationship budget before actual display locations and dependencies.
		{"take", `SELECT jsonb_build_object('row',to_jsonb(r),'entity',to_jsonb(e),'take',to_jsonb(r)) r FROM takes r` + usageImpactJoins("r") + where + ordered},
	}
	for _, q := range queries {
		before := len(s.out.Coverage.Parts)
		err := s.records(q.kind, q.sql, args, s.remainingRecords, func(raw json.RawMessage) error {
			var v usageImpactJoined
			if json.Unmarshal(raw, &v) != nil {
				return errUsageImpactInvalid
			}
			if _, ok := s.branches[v.Row.Branch]; !ok {
				// A branch outside the explicit cap remains unscanned, not a
				// guessed invalid asset relationship.
				if s.out.Counts.Branches >= s.out.Limits.Branches {
					s.partial("branch_limit")
					return nil
				}
				return errUsageImpactInvalid
			}
			return s.project(q.kind, v)
		})
		if err != nil {
			return err
		}
		if len(s.out.Coverage.Parts) > before {
			s.remainingRecords -= s.out.Coverage.Parts[len(s.out.Coverage.Parts)-1].Scanned
		}
	}
	return nil
}

func (s *usageImpactScan) project(kind string, v usageImpactJoined) error {
	r := v.Row
	if kind == "layer" {
		return s.layers(r)
	}
	if kind == "binding" {
		return s.binding(v)
	}
	if kind == "transcript" {
		return s.transcript(v)
	}
	if kind == "clip" && r.Kind == "media" {
		if v.Take.ID == "" || v.Entity.ID == "" || v.Take.Entity != v.Entity.ID || r.Entity != v.Entity.ID || v.Track.ID != r.Track || v.Timeline.ID != r.Timeline || v.Track.Timeline != r.Timeline || v.Track.ID == "" || v.Timeline.ID == "" {
			return errUsageImpactInvalid
		}
	}
	if kind == "take" && (v.Entity.ID == "" || r.Entity != v.Entity.ID) {
		return errUsageImpactInvalid
	}
	if kind == "board" && (v.Entity.ID == "" || r.Entity != v.Entity.ID || v.SelectedCount > 1 || (v.SelectedCount == 1 && (v.Take.ID == "" || v.Take.Entity != v.Entity.ID))) {
		return errUsageImpactInvalid
	}
	assetID := v.Take.Asset
	item, matched, err := s.base(kind, "location", r, assetID, v.Entity, v.Take)
	if err != nil || !matched {
		return err
	}
	if v.Entity.ID == "" || v.Take.ID == "" {
		return errUsageImpactInvalid
	}
	switch kind {
	case "take":
		if r.Entity != v.Entity.ID {
			return errUsageImpactInvalid
		}
		item.Category, item.Surface, item.Status = "inventory", "candidates", r.Status
	case "board":
		if r.Entity != v.Entity.ID || v.SelectedCount != 1 || !v.Take.Selected {
			return errUsageImpactInvalid
		}
		item.Surface, item.VersionPolicy, item.Hidden = "canvas", "current", r.Hidden
	case "clip":
		if r.Kind != "media" || r.Take != v.Take.ID || r.Entity != v.Entity.ID || r.Start < 0 || r.Duration <= 0 || r.Timebase <= 0 || r.SourceTimebase <= 0 || r.SourceIn < 0 || r.Rate.Numerator <= 0 || r.Rate.Denominator <= 0 {
			return errUsageImpactInvalid
		}
		for _, x := range []usageImpactRecord{v.Track, v.Timeline} {
			if x.ID == "" || x.Workspace != r.Workspace || x.Project != r.Project || x.Branch != r.Branch || x.Revision < 1 {
				return errUsageImpactInvalid
			}
		}
		if v.Track.ID != r.Track || v.Timeline.ID != r.Timeline || v.Track.Timeline != r.Timeline {
			return errUsageImpactInvalid
		}
		end := new(big.Rat).SetInt64(r.Duration)
		end.Mul(end, new(big.Rat).SetFrac64(r.SourceTimebase, r.Timebase))
		end.Mul(end, new(big.Rat).SetFrac64(r.Rate.Numerator, r.Rate.Denominator))
		end.Add(end, new(big.Rat).SetInt64(r.SourceIn))
		if !strings.HasPrefix(item.Asset.MIMEType, "image/") {
			if item.Asset.DurationMs <= 0 || new(big.Rat).Mul(end, new(big.Rat).SetFrac64(1000, r.SourceTimebase)).Cmp(new(big.Rat).SetInt64(item.Asset.DurationMs)) > 0 {
				return errUsageImpactInvalid
			}
		}
		item.Surface = "timeline"
		item.Clip = &domain.AssetUsageImpactClip{TimelineID: r.Timeline, TimelineRevision: v.Timeline.Revision, TrackID: r.Track, TrackName: v.Track.Name, TrackLocked: v.Track.Locked, StartTick: r.Start, DurationTick: r.Duration, Timebase: r.Timebase, SourceInTick: r.SourceIn, SourceTimebase: r.SourceTimebase, RateNumerator: r.Rate.Numerator, RateDenominator: r.Rate.Denominator, SourceOutNumerator: end.Num().String(), SourceOutDenominator: end.Denom().String()}
	}
	s.emit(item)
	return nil
}

func (s *usageImpactScan) layers(r usageImpactRecord) error {
	var props struct {
		Elements []json.RawMessage `json:"elements"`
	}
	if len(r.Properties) == 0 || bytes.Equal(r.Properties, []byte("null")) {
		return nil
	}
	if json.Unmarshal(r.Properties, &props) != nil {
		return errUsageImpactInvalid
	}
	type layer struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		AssetID string `json:"assetId"`
		Hidden  bool   `json:"hidden"`
	}
	seen := map[string]int{}
	for _, raw := range props.Elements {
		var l layer
		if json.Unmarshal(raw, &l) == nil && l.ID != "" {
			seen[l.ID]++
		}
	}
	invalid := false
	for _, raw := range props.Elements {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		var l layer
		if json.Unmarshal(raw, &l) != nil {
			invalid = true
			continue
		}
		if l.AssetID == "" {
			continue
		}
		item, matched, err := s.base("layer", "location", r, l.AssetID, r, usageImpactRecord{})
		if err != nil {
			invalid = true
			continue
		}
		if !matched {
			continue
		}
		if l.ID == "" || len(l.ID) > 300 || seen[l.ID] != 1 || l.Type != "image" {
			invalid = true
			continue
		}
		item.Key += ":" + l.ID
		item.LayerID = l.ID
		item.Surface = "design"
		item.Hidden = l.Hidden
		s.emit(item)
	}
	if invalid {
		return errUsageImpactInvalid
	}
	return nil
}

func (s *usageImpactScan) binding(v usageImpactJoined) error {
	var spec domain.ReferenceSpec
	if json.Unmarshal(v.Row.Spec, &spec) != nil {
		return errUsageImpactInvalid
	}
	if spec.Status != "confirmed" {
		return nil
	}
	if validReference(spec) != nil || spec.SourceEntityID != v.Row.SourceEntity || spec.SourceEntityID != v.Entity.ID {
		return errUsageImpactInvalid
	}
	if spec.TargetEntityID != "" && (v.Row.TargetEntity == nil || *v.Row.TargetEntity != spec.TargetEntityID || v.Target.ID != spec.TargetEntityID) {
		return errUsageImpactInvalid
	}
	if spec.TargetEntityID == "" && v.Row.TargetEntity != nil && *v.Row.TargetEntity != "" {
		return errUsageImpactInvalid
	}
	assetID := v.Take.Asset
	if spec.VersionPolicy == "fixed" {
		var frozen struct {
			EntityID       string `json:"entityId"`
			EntityRevision int64  `json:"entityRevision"`
			TakeID         string `json:"takeId"`
			Asset          struct {
				ID  string `json:"id"`
				SHA string `json:"sha256"`
			} `json:"asset"`
		}
		if json.Unmarshal(v.Row.SourceSnapshot, &frozen) != nil {
			return errUsageImpactInvalid
		}
		if frozen.EntityID != spec.SourceEntityID || frozen.EntityRevision != spec.SourceRevision {
			return errUsageImpactInvalid
		}
		if frozen.Asset.ID == "" && spec.TakeID == "" {
			return nil
		} // text-only binding, no asset
		if frozen.EntityID != spec.SourceEntityID || frozen.EntityRevision != spec.SourceRevision || frozen.TakeID != spec.TakeID || v.Take.ID != spec.TakeID || frozen.Asset.ID != assetID {
			return errUsageImpactInvalid
		}
		if a, ok := s.assets[assetID]; ok && a.SHA256 != frozen.Asset.SHA {
			return errUsageImpactInvalid
		}
	} else if v.SelectedCount > 1 {
		return errUsageImpactInvalid
	}
	if assetID == "" {
		return nil
	} // current text-only source
	item, matched, err := s.base("binding", "dependency", v.Row, assetID, v.Entity, v.Take)
	if err != nil || !matched {
		return err
	}
	item.Surface = "references"
	item.VersionPolicy = spec.VersionPolicy
	item.SourceRevision = spec.SourceRevision
	item.TargetEntityID = spec.TargetEntityID
	item.Status = "confirmed"
	if spec.SourceRevision != v.Entity.Revision {
		if spec.VersionPolicy == "fixed" {
			item.Status = "fixed_older"
		} else {
			item.Status = "current_changed"
		}
	}
	s.emit(item)
	return nil
}

func (s *usageImpactScan) transcript(v usageImpactJoined) error {
	var source domain.TranscriptSource
	if json.Unmarshal(v.Row.Source, &source) != nil {
		return errUsageImpactInvalid
	}
	item, matched, err := s.base("transcript", "dependency", v.Row, source.AssetID, v.Entity, v.Take)
	if err != nil || !matched {
		return err
	}
	if v.Entity.ID == "" || v.Take.ID == "" || source.EntityID != v.Entity.ID || source.TakeID != v.Take.ID || source.EntityRevision < 1 || source.TakeRevision < 1 || source.SHA256 != item.Asset.SHA256 || source.MIME != item.Asset.MIMEType || source.Timebase != 1000 || source.DurationTick <= 0 || source.DurationTick != item.Asset.DurationMs || source.StartTick < 0 || source.EndTick <= source.StartTick || source.EndTick > source.DurationTick || (!strings.HasPrefix(item.Asset.MIMEType, "video/") && !strings.HasPrefix(item.Asset.MIMEType, "audio/")) {
		return errUsageImpactInvalid
	}
	item.Surface = "transcript"
	item.SourceRevision = source.TakeRevision
	item.SourceRange = &domain.AssetUsageImpactSourceRange{StartTick: source.StartTick, EndTick: source.EndTick, Timebase: source.Timebase}
	s.emit(item)
	return nil
}

// AssetUsageImpact reads the current declared relationship types only. A
// complete result never claims that historical/brand/external uses were read.
func (s *Store) AssetUsageImpact(ctx context.Context, p Principal, anchorID string, limit int, cursor string) (out domain.AssetUsageImpactResult, err error) {
	limits := domain.CurrentAssetUsageImpactLimits()
	bounded, cancel := context.WithTimeout(ctx, time.Duration(limits.DurationSeconds)*time.Second)
	defer cancel()
	defer func() {
		if err != nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || bounded.Err() != nil) {
			out = domain.AssetUsageImpactResult{}
			err = domain.E("usage_impact_unavailable", "使用清单暂时无法完成核验，请重新读取")
		}
	}()
	if !domain.ValidID(anchorID) {
		return out, domain.E("invalid_argument", "素材身份必须有效")
	}
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > limits.Page {
		return out, domain.E("invalid_argument", "使用清单每页须为1至100项")
	}
	anchor, err := s.Asset(bounded, p, anchorID)
	if err != nil {
		return out, err
	}
	anchorProject := domain.String(anchor, "project_id")
	if err = s.CheckProject(bounded, p, anchorProject); err != nil {
		return out, err
	}
	out = domain.AssetUsageImpactResult{SchemaVersion: 1, ProjectionVersion: domain.AssetUsageImpactVersion, Scope: "workspace", Items: []domain.AssetUsageImpactItem{}, Limits: limits, Coverage: domain.AssetUsageImpactCoverage{Complete: true, Parts: []domain.AssetUsageImpactCoveragePart{}, Reasons: []string{}, NotScanned: []string{"brand_pins_and_lineage", "captions", "collections", "historical_snapshots_and_deliveries", "provenance_and_derivatives", "external_copies"}}}
	out.Anchor = domain.AssetUsageImpactAsset{ID: anchorID, ProjectID: anchorProject, Name: domain.String(anchor, "name"), MIMEType: domain.String(anchor, "mime_type"), SHA256: domain.String(anchor, "sha256"), Size: int64(domain.Number(anchor, "size")), DurationMs: int64(domain.Number(anchor, "duration_ms")), Identity: "exact"}
	_, hashErr := hex.DecodeString(out.Anchor.SHA256)
	if len(out.Anchor.SHA256) != 64 || hashErr != nil || out.Anchor.Size <= 0 {
		return domain.AssetUsageImpactResult{}, domain.E("invalid_argument", "原件缺少可核对的字节身份")
	}
	after := usageImpactCursor{Schema: 1, Version: domain.AssetUsageImpactVersion, Workspace: p.WorkspaceID, Anchor: anchorID, SHA: out.Anchor.SHA256, Size: out.Anchor.Size, Limit: limit}
	if cursor != "" {
		var decoded usageImpactCursor
		decoded, err = usageImpactDecode(cursor)
		if err != nil {
			return out, err
		}
		expected := after
		expected.Offset = decoded.Offset
		expected.Digest = decoded.Digest
		if decoded != expected || decoded.Offset < 0 || len(decoded.Digest) != 64 {
			return out, domain.E("invalid_argument", "翻页标识不属于当前使用清单")
		}
		after = decoded
	}
	tx, err := s.Pool.BeginTx(bounded, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(bounded)
	scan := usageImpactScan{ctx: bounded, tx: tx, p: p, out: &out, digest: sha256.New(), assets: map[string]domain.AssetUsageImpactAsset{}, projects: map[string]domain.AssetUsageImpactProject{}, branches: map[string]domain.AssetUsageImpactBranch{}, branchProjects: map[string]string{}, remainingRecords: limits.Records, remainingBytes: limits.Bytes, offset: after.Offset, limit: limit}
	anchorJSON, _ := json.Marshal(out.Anchor)
	scan.digest.Write(anchorJSON)
	assetQuery := `SELECT jsonb_build_object('id',a.id,'projectId',a.project_id,'name',a.name,'mimeType',a.mime_type,'sha256',a.sha256,'size',a.size,'durationMs',a.duration_ms,'project',jsonb_build_object('id',p.id,'name',p.name,'status',p.status,'revision',p.revision)) r FROM assets a JOIN projects p ON p.id=a.project_id AND p.workspace_id=a.workspace_id WHERE a.workspace_id=$1 AND a.sha256=$2 AND a.size=$3 ORDER BY (a.id=$4::uuid) DESC,a.project_id,a.id`
	err = scan.records("asset", assetQuery, []any{p.WorkspaceID, out.Anchor.SHA256, out.Anchor.Size, anchorID}, limits.Assets, func(raw json.RawMessage) error {
		var row struct {
			domain.AssetUsageImpactAsset
			Project domain.AssetUsageImpactProject `json:"project"`
		}
		if json.Unmarshal(raw, &row) != nil {
			return errUsageImpactInvalid
		}
		if row.Project.ID != row.ProjectID || !domain.ValidID(row.ID) || row.Project.Revision < 1 {
			return errUsageImpactInvalid
		}
		if _, ok := scan.projects[row.ProjectID]; !ok && len(scan.projects) >= limits.Projects {
			scan.partial("project_limit")
			return nil
		}
		row.Identity = "same_bytes"
		if row.ID == anchorID {
			row.Identity = "exact"
		}
		scan.assets[row.ID] = row.AssetUsageImpactAsset
		scan.projects[row.ProjectID] = row.Project
		return nil
	})
	if err != nil {
		return out, err
	}
	// The same original Asset can be consumed by a registered episode Take.
	// Include actual Take projects in impact coverage, without inventing a new
	// Asset owner or treating a provenance string as a sharing grant.
	originAssetIDs := []string{}
	for id := range scan.assets {
		originAssetIDs = append(originAssetIDs, id)
	}
	sort.Strings(originAssetIDs)
	scan.foreignAssets = map[string]bool{}
	err = scan.records("take-project", `SELECT to_jsonb(p) r FROM projects p WHERE p.workspace_id=$1 AND EXISTS(SELECT 1 FROM takes t WHERE t.workspace_id=p.workspace_id AND t.project_id=p.id AND t.asset_id=ANY($2::uuid[])) ORDER BY p.id`, []any{p.WorkspaceID, originAssetIDs}, limits.Projects, func(raw json.RawMessage) error {
		var project domain.AssetUsageImpactProject
		if json.Unmarshal(raw, &project) != nil || !domain.ValidID(project.ID) || project.Revision < 1 {
			return errUsageImpactInvalid
		}
		if _, ok := scan.projects[project.ID]; !ok && len(scan.projects) >= limits.Projects {
			scan.partial("project_limit")
			return nil
		}
		scan.projects[project.ID] = project
		return nil
	})
	if err != nil {
		return out, err
	}
	err = scan.records("registered-original", `SELECT DISTINCT jsonb_build_object('project',g.project_id,'asset',g.asset_id) r FROM project_asset_references g JOIN takes t ON t.id=g.take_id AND t.workspace_id=g.workspace_id AND t.project_id=g.project_id AND t.branch_id=g.branch_id AND t.entity_id=g.entity_id AND t.asset_id=g.asset_id WHERE g.workspace_id=$1 AND g.asset_id=ANY($2::uuid[]) ORDER BY r`, []any{p.WorkspaceID, originAssetIDs}, limits.Records, func(raw json.RawMessage) error {
		var row struct {
			Project string
			Asset   string
		}
		if json.Unmarshal(raw, &row) != nil {
			return errUsageImpactInvalid
		}
		scan.foreignAssets[row.Project+":"+row.Asset] = true
		return nil
	})
	if err != nil {
		return out, err
	}
	projectIDs := make([]string, 0, len(scan.projects))
	for id := range scan.projects {
		projectIDs = append(projectIDs, id)
	}
	sort.Strings(projectIDs)
	// Current policy is effective workspace membership. Check every selected
	// project with the same predicate inside the read snapshot, not only anchor.
	for _, id := range projectIDs {
		var allowed bool
		if err = tx.QueryRow(bounded, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL)`, id, p.WorkspaceID, p.UserID).Scan(&allowed); err != nil {
			return out, err
		}
		if !allowed {
			return domain.AssetUsageImpactResult{}, domain.E("forbidden", "使用清单读取权限已变化")
		}
	}
	err = scan.records("branch", `SELECT jsonb_build_object('id',b.id,'name',b.name,'revision',b.revision,'projectId',b.project_id) r FROM branches b WHERE b.workspace_id=$1 AND b.project_id=ANY($2::uuid[]) ORDER BY b.project_id,b.id`, []any{p.WorkspaceID, projectIDs}, limits.Branches, func(raw json.RawMessage) error {
		var row struct {
			domain.AssetUsageImpactBranch
			ProjectID string `json:"projectId"`
		}
		if json.Unmarshal(raw, &row) != nil || !domain.ValidID(row.ID) || row.Revision < 1 {
			return errUsageImpactInvalid
		}
		scan.branches[row.ID] = row.AssetUsageImpactBranch
		scan.branchProjects[row.ID] = row.ProjectID
		return nil
	})
	if err != nil {
		return out, err
	}
	out.Counts.Assets = len(scan.assets)
	out.Counts.Projects = len(scan.projects)
	out.Counts.Branches = len(scan.branches)
	if err = scan.relations(projectIDs); err != nil {
		return out, err
	}
	// The bounded identity map is needed before scanning references, but its
	// inventory rows must not push actual uses behind thousands of originals.
	assetIDs := make([]string, 0, len(scan.assets))
	for id := range scan.assets {
		assetIDs = append(assetIDs, id)
	}
	sort.Slice(assetIDs, func(i, j int) bool {
		if assetIDs[i] == anchorID {
			return assetIDs[j] != anchorID
		}
		if assetIDs[j] == anchorID {
			return false
		}
		a, b := scan.assets[assetIDs[i]], scan.assets[assetIDs[j]]
		if a.ProjectID != b.ProjectID {
			return a.ProjectID < b.ProjectID
		}
		return a.ID < b.ID
	})
	for _, id := range assetIDs {
		a := scan.assets[id]
		scan.emit(domain.AssetUsageImpactItem{Key: "asset:" + id, Kind: "asset", Category: "inventory", ResourceID: id, Asset: a, Project: scan.projects[a.ProjectID], Surface: "assets", VersionPolicy: "immutable", Status: "stored"})
	}
	for i := range out.Coverage.Parts {
		if out.Coverage.Parts[i].Kind == "asset" {
			out.Coverage.Parts[i].Matched = len(assetIDs)
		}
	}
	coverageJSON, _ := json.Marshal(out.Coverage)
	scan.digest.Write(coverageJSON)
	out.Digest = hex.EncodeToString(scan.digest.Sum(nil))
	out.Counts.Complete = out.Coverage.Complete
	if cursor != "" && (after.Digest != out.Digest || after.Offset > out.Counts.Items) {
		return domain.AssetUsageImpactResult{}, domain.E("usage_impact_stale", "使用位置或读取范围已变化，请重新查看影响清单")
	}
	if after.Offset+len(out.Items) < out.Counts.Items {
		next := after
		next.Offset += len(out.Items)
		next.Digest = out.Digest
		out.NextCursor = usageImpactEncode(next)
	}
	if err = tx.Commit(bounded); err != nil {
		return out, err
	}
	for _, id := range projectIDs {
		if err = s.CheckProject(bounded, p, id); err != nil {
			var e *domain.Error
			if errors.As(err, &e) && e.Code == "not_found" {
				return domain.AssetUsageImpactResult{}, domain.E("forbidden", "使用清单读取权限已变化")
			}
			return domain.AssetUsageImpactResult{}, err
		}
	}
	// Even an empty/limited inventory must recheck the original entry scope.
	if err = s.CheckProject(bounded, p, anchorProject); err != nil {
		var e *domain.Error
		if errors.As(err, &e) && e.Code == "not_found" {
			return domain.AssetUsageImpactResult{}, domain.E("forbidden", "使用清单读取权限已变化")
		}
		return domain.AssetUsageImpactResult{}, err
	}
	return out, nil
}
