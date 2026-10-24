package harness

import (
	"encoding/json"
)

// This is the actual adapter surface of this text-only planning task. It is
// frozen at preparation; it never infers media execution from model marketing,
// a global account's tools, or a proposed camera/audio route.
func dramaDirectorCapabilityResource() DramaFrozenResource {
	feature := func(id string, available bool) map[string]any {
		return map[string]any{"featureId": id, "supported": available, "adapterVerified": available, "productionValidated": false, "limits": []string{"text planning only; explicit human review and adoption required"}, "unverified": []string{"No media generation, visual observation, audio observation or production-quality validation in this task"}}
	}
	raw := marshal(map[string]any{"capabilityRefId": "director-capabilities", "features": []any{feature("planning.text", true), feature("media.production", false), feature("media.observation", false), feature("audio.observation", false)}})
	return DramaFrozenResource{InputRefID: "director-capabilities", Kind: "capabilities", ID: "director-text-planning-v1", Revision: 1, Digest: dramaHash(json.RawMessage(raw)), Data: raw}
}

func dramaDirectorReadCapabilities(b DramaTaskBinding, args json.RawMessage) (json.RawMessage, error) {
	var request struct {
		InputRefID         string   `json:"inputRefId"`
		RequiredFeatureIDs []string `json:"requiredFeatureIds"`
	}
	if json.Unmarshal(args, &request) != nil || b.RoleID != "director" || request.InputRefID != "director-capabilities" {
		return nil, invocationError("DRAMA_RESOURCE_DENIED", "只可读取本导演任务冻结的能力资料")
	}
	for _, r := range b.Resources {
		if r.InputRefID == request.InputRefID && r.Kind == "capabilities" && r.Digest == dramaHash(r.Data) {
			var cap struct {
				Features []struct {
					ID string `json:"featureId"`
				} `json:"features"`
			}
			if json.Unmarshal(r.Data, &cap) != nil {
				return nil, invocationError("DRAMA_RESOURCE_INVALID", "固定能力快照无法读取")
			}
			registered := map[string]bool{}
			for _, f := range cap.Features {
				registered[f.ID] = true
			}
			for _, id := range request.RequiredFeatureIDs {
				if !registered[id] {
					return nil, invocationError("DRAMA_CAPABILITY_UNKNOWN", "所请求功能未在本任务能力快照登记")
				}
			}
			return r.Data, nil
		}
	}
	return nil, invocationError("DRAMA_RESOURCE_INVALID", "缺少本任务固定能力快照")
}
