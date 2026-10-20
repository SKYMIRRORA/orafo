package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"unicode/utf8"
)

type AssetSearchAssetRecord struct {
	Asset            domain.AssetSearchAsset
	Size             int64
	DurationMs       int64
	MetadataID       string
	MetadataRevision int64
	Metadata         domain.AssetMetadataValues
}
type AssetSearchSegmentRecord struct {
	ID           string
	Revision     int64
	Source       domain.TranscriptSource
	Segment      domain.TranscriptSegment
	AssetExists  bool
	BindingValid bool
	RecordSHA256 string
}
type AssetSearchInventory struct {
	ProjectRevision int64
	BranchRevision  int64
	Assets          []AssetSearchAssetRecord
	Segments        []AssetSearchSegmentRecord
	TotalAssets     int
	TotalText       int
	TotalSegments   int
	TotalDocuments  int
}

// This constant is only interpolated as fixed SQL. User input is always bound.
const assetSearchMediaSQL = `($3='all' OR CASE WHEN a.mime_type LIKE 'image/%' THEN 'image' WHEN a.mime_type LIKE 'video/%' THEN 'video' WHEN a.mime_type LIKE 'audio/%' THEN 'audio' WHEN a.mime_type LIKE 'text/%' THEN 'text' ELSE 'other' END=$3)`

func (s *Store) AssetSearchInventory(ctx context.Context, p Principal, project, branch, media, source string, target ...string) (AssetSearchInventory, error) {
	v := AssetSearchInventory{Assets: []AssetSearchAssetRecord{}, Segments: []AssetSearchSegmentRecord{}}
	assetID, transcriptID := "", ""
	if len(target) > 0 {
		if len(target) != 2 || !domain.ValidID(target[0]) || target[1] != "" && !domain.ValidID(target[1]) {
			return v, domain.E("invalid_argument", "检索来源身份无效")
		}
		assetID, transcriptID = target[0], target[1]
	}
	if !domain.ValidID(project) || !domain.ValidID(branch) {
		return v, domain.E("invalid_argument", "项目与方案ID必须有效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return v, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return v, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return v, e
	}
	if e = tx.QueryRow(ctx, `SELECT p.revision,b.revision FROM projects p JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND b.id=$2`, project, branch).Scan(&v.ProjectRevision, &v.BranchRevision); e != nil {
		return v, e
	}
	// Keep the branch argument bound even for project-shared assets.
	if e = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE a.mime_type LIKE 'text/%') FROM assets a WHERE a.project_id=$1 AND $2::uuid IS NOT NULL AND ($4='' OR a.id::text=$4) AND `+assetSearchMediaSQL, project, branch, media, assetID).Scan(&v.TotalAssets, &v.TotalText); e != nil {
		return v, e
	}
	limits := domain.CurrentAssetSearchLimits()
	rr, e := tx.Query(ctx, `SELECT a.id::text,a.name,a.mime_type,a.sha256,a.size,a.duration_ms,COALESCE(m.id::text,''),COALESCE(m.revision,0),COALESCE(m.display_name,a.name),COALESCE(m.tags,'[]'::jsonb),COALESCE(m.purpose,'') FROM assets a LEFT JOIN asset_metadata m ON m.asset_id=a.id AND m.project_id=a.project_id WHERE a.project_id=$1 AND $2::uuid IS NOT NULL AND ($4='' OR a.id::text=$4) AND `+assetSearchMediaSQL+` ORDER BY a.id LIMIT $5`, project, branch, media, assetID, limits.Assets)
	if e != nil {
		return v, e
	}
	for rr.Next() {
		var a AssetSearchAssetRecord
		var tags []byte
		if e = rr.Scan(&a.Asset.ID, &a.Asset.Name, &a.Asset.MIMEType, &a.Asset.SHA256, &a.Size, &a.DurationMs, &a.MetadataID, &a.MetadataRevision, &a.Metadata.DisplayName, &tags, &a.Metadata.Purpose); e != nil {
			rr.Close()
			return v, e
		}
		if e = json.Unmarshal(tags, &a.Metadata.Tags); e != nil {
			rr.Close()
			return v, e
		}
		a.Asset.DisplayName = a.Metadata.DisplayName
		v.Assets = append(v.Assets, a)
	}
	e = rr.Err()
	rr.Close()
	if e != nil {
		return v, e
	}
	if source == "all" || source == "transcript" {
		// Read current document rows only. Historical transcript_revisions are never searched.
		const joined = ` FROM transcripts t LEFT JOIN assets a ON a.id::text=t.source->>'assetId' AND a.project_id=t.project_id WHERE t.project_id=$1 AND t.branch_id=$2 AND ($4='' OR t.source->>'assetId'=$4) AND ($5='' OR t.id::text=$5) AND `
		if e = tx.QueryRow(ctx, `SELECT count(*),COALESCE(sum(jsonb_array_length(t.document->'segments')),0)`+joined+assetSearchMediaSQL, project, branch, media, assetID, transcriptID).Scan(&v.TotalDocuments, &v.TotalSegments); e != nil {
			return v, e
		}
		rr, e = tx.Query(ctx, `SELECT t.id::text,t.revision,t.source,z.segment,a.id IS NOT NULL,EXISTS(SELECT 1 FROM takes k JOIN creative_entities n ON n.id=k.entity_id WHERE k.id::text=t.source->>'takeId' AND k.entity_id::text=t.source->>'entityId' AND k.asset_id=a.id AND k.project_id=t.project_id AND k.branch_id=t.branch_id AND n.project_id=t.project_id AND n.branch_id=t.branch_id) FROM transcripts t LEFT JOIN assets a ON a.id::text=t.source->>'assetId' AND a.project_id=t.project_id CROSS JOIN LATERAL jsonb_array_elements(t.document->'segments') WITH ORDINALITY z(segment,ordinal) WHERE t.project_id=$1 AND t.branch_id=$2 AND ($4='' OR t.source->>'assetId'=$4) AND ($5='' OR t.id::text=$5) AND `+assetSearchMediaSQL+` ORDER BY a.id,t.id,z.ordinal LIMIT $6`, project, branch, media, assetID, transcriptID, limits.TranscriptSegments)
		if e != nil {
			return v, e
		}
		cp := 0
		for rr.Next() {
			var segment AssetSearchSegmentRecord
			var original, body []byte
			if e = rr.Scan(&segment.ID, &segment.Revision, &original, &body, &segment.AssetExists, &segment.BindingValid); e != nil {
				rr.Close()
				return v, e
			}
			// A malformed field invalidates this saved segment, not the other
			// sources. Bind its exact raw representation into pagination too.
			h := sha256.New()
			h.Write(original)
			h.Write([]byte{0})
			h.Write(body)
			segment.RecordSHA256 = hex.EncodeToString(h.Sum(nil))
			if json.Unmarshal(original, &segment.Source) != nil {
				segment.BindingValid = false
			}
			if json.Unmarshal(body, &segment.Segment) != nil {
				segment.BindingValid = false
			}
			cp += utf8.RuneCountInString(segment.Segment.Text)
			if cp > limits.ScanCp {
				break
			}
			v.Segments = append(v.Segments, segment)
		}
		e = rr.Err()
		rr.Close()
		if e != nil {
			return v, e
		}
	}
	return v, tx.Commit(ctx)
}
