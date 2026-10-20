package httpapi

import (
	"reflect"

	"orafo/internal/domain"
)

func assetReferenceLimitsSchema() domain.Row {
	m := domain.DefaultAssetReferenceScanLimits()
	integer := func(maximum any) domain.Row {
		return domain.Row{"type": "integer", "minimum": 1, "maximum": maximum, "default": maximum}
	}
	return obj(domain.Row{"records": integer(m.Records), "bytes": integer(m.Bytes), "recordBytes": integer(m.RecordBytes), "references": integer(m.References)})
}

func assetReferenceScanSchema() domain.Row {
	s := briefTypeSchema(reflect.TypeOf(domain.AssetReferenceScanResult{}))
	p := s["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	p["scannerVersion"] = domain.Row{"type": "string", "const": domain.AssetReferenceScanVersion}
	p["projectId"] = UUIDSchema()
	p["complete"] = domain.Row{"type": "boolean", "const": false, "description": "G1 does not cover every authoritative reference domain; never deletion authorization."}
	for name, value := range map[string]string{"schemaCoverage": "not-scanned", "physicalClosure": "not-authorized", "reclaimability": "not-determined"} {
		p[name] = domain.Row{"type": "string", "const": value}
	}
	p["reclaimableOriginalBytes"] = domain.Row{"type": "null", "description": "Unknown; never zero bytes or deletion eligibility."}
	limits := assetReferenceLimitsSchema()
	limits["required"] = []string{"records", "bytes", "recordBytes", "references"}
	p["limits"] = limits
	assets := p["assets"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)
	assets["assetId"] = UUIDSchema()
	assets["state"] = domain.Row{"type": "string", "const": "protected"}
	coverage := p["coverage"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)
	coverage["status"] = domain.Row{"type": "string", "enum": []string{"complete", "incomplete", "not-scanned"}, "description": "Applies only to the named extractor; does not override top-level complete:false."}
	return s
}

func assetReferenceScanMCPTool() domain.Row {
	return domain.Row{
		"name":         "asset.references.inspect",
		"description":  "Read an as-of protected-asset reference diagnostic for an explicit project, including declared historical inventories and changed rows. Global coverage stays incomplete and reclaimableOriginalBytes is null. No deletion authorization, physical storage scan, provider call, worker dispatch or mutation. Lower limits to reduce work. Reports over 2 MiB fail without partial output; authenticated HTTP supports 8 MiB.",
		"inputSchema":  obj(domain.Row{"projectId": UUIDSchema(), "limits": assetReferenceLimitsSchema()}, "projectId"),
		"outputSchema": assetReferenceScanSchema(),
		"annotations":  domain.Row{"readOnlyHint": true, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false},
	}
}

func registerAssetReferenceScanOpenAPI(paths, schemas domain.Row) {
	schemas["AssetReferenceScanResult"] = assetReferenceScanSchema()
	schemas["AssetReferenceScanLimits"] = assetReferenceLimitsSchema()
	props := assetReferenceLimitsSchema()["properties"].(domain.Row)
	parameters := []domain.Row{}
	for _, name := range []string{"records", "bytes", "recordBytes", "references"} {
		parameters = append(parameters, domain.Row{"name": name, "in": "query", "schema": props[name], "description": "Optional maximum work budget, no greater than the default; one positive decimal integer only."})
	}
	paths["/projects/{projectID}/asset-reference-scan"] = domain.Row{"get": domain.Row{
		"summary":     "Read protected original references and explicit scanner coverage",
		"description": "Authenticated read-only, private no-store project diagnostic. Viewer/editor/owner and read/write bearer may read within the current workspace. Reads ownership/current branches/takes/clips/fixed media exports plus declared snapshot, BranchState and command changed-row references. Unknown, damaged or truncated history stays incomplete. Global complete is always false; reclaimableOriginalBytes is always null. No body, deletion eligibility, object keys, raw payloads, provider calls or writes. Membership and credentials are rechecked before publishing. Output over 8 MiB fails without a partial report. No snapshot continuation is offered.",
		"parameters":  parameters,
		"responses": domain.Row{
			"200": domain.Row{"description": "As-of protected-asset diagnostic, including explicit incomplete/not-scanned coverage", "content": domain.Row{"application/json": domain.Row{"schema": ref("AssetReferenceScanResult")}}},
			"400": domain.Row{"description": "invalid_argument; malformed ID, body, query or budget"},
			"401": domain.Row{"description": "unauthenticated; missing/revoked credential or changed account/workspace"},
			"403": domain.Row{"description": "forbidden; membership or scope denied/changed"},
			"404": domain.Row{"description": "not_found; project unavailable in current workspace"},
			"413": domain.Row{"description": "asset_reference_response_limit; lower budgets, no partial report returned"},
			"503": domain.Row{"description": "asset_reference_scan_unavailable; bounded database read/authentication recheck could not finish, no partial report"},
		},
	}}
}
