package httpapi

import (
	"sort"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

// The creator may read active preparation caps/references, never Developer
// prompt/recipe documents. This endpoint is not a configuration maintenance API.
func registerCreativeTeamPreparePolicyOpenAPI(paths, schemas domain.Row) {
	taskTypes, roleIDs := []string{}, []string{}
	seenRoles := map[string]bool{}
	for _, task := range drama.Catalog().Tasks {
		if task.Available {
			taskTypes = append(taskTypes, task.TaskType)
			if !seenRoles[task.RoleID] {
				roleIDs = append(roleIDs, task.RoleID)
				seenRoles[task.RoleID] = true
			}
		}
	}
	sort.Strings(taskTypes)
	sort.Strings(roleIDs)
	refSchema := func(kind string) domain.Row {
		return obj(domain.Row{"kind": rwfEnum(kind), "id": StringSchema(), "revision": rwfInt(1, 9007199254740991), "digest": rwfHash()}, "kind", "id", "revision", "digest")
	}
	limits := domain.Row{}
	keys := []string{}
	for key, max := range creativeteam.HardLimits() {
		min := 1
		if max == 0 || key == "maxSemanticReworkRounds" {
			min = 0
		}
		if key == "inputTokenLimit" || key == "maxContextBytes" {
			min = 1024
		}
		if key == "deadlineMs" {
			min = 1000
		}
		limits[key] = rwfInt(min, int(max))
		keys = append(keys, key)
	}
	sort.Strings(keys)
	schemas["DramaPreparePolicy"] = obj(domain.Row{"projectId": UUIDSchema(), "branchId": UUIDSchema(), "targetObjectId": UUIDSchema(), "taskType": rwfEnum(taskTypes...), "roleId": rwfEnum(roleIDs...), "roleRevision": domain.Row{"type": "integer", "const": 1}, "available": domain.Row{"type": "boolean", "const": true}, "policyDigest": rwfHash(), "definitionSource": rwfEnum("legacy_builtin", "creative_team"), "definitionRef": refSchema("definition"), "recipeRef": refSchema("recipe"), "memberName": StringSchema(), "limits": obj(limits, keys...)}, "projectId", "branchId", "targetObjectId", "taskType", "roleId", "roleRevision", "available", "policyDigest", "definitionSource", "limits")
	schemas["DramaPreparePolicy"].(domain.Row)["properties"].(domain.Row)["memoryPolicy"] = obj(domain.Row{"mode": rwfEnum("disabled", "confirmed_project"), "maxEntries": rwfInt(0, 20), "maxCharacters": rwfInt(0, 8000)}, "mode")
	schemas["DramaPreparePolicy"].(domain.Row)["properties"].(domain.Row)["knowledgePolicy"] = obj(domain.Row{"mode": rwfEnum("disabled", "confirmed_workspace"), "maxEntries": rwfInt(0, 3), "maxCharacters": rwfInt(0, 12000)}, "mode")
	schemas["DramaPreparePolicy"].(domain.Row)["properties"].(domain.Row)["model"] = StringSchema()
	schemas["DramaPreparePolicy"].(domain.Row)["properties"].(domain.Row)["configurationId"] = rwfHash()
	if prepared, ok := schemas["DramaProductionPrepared"].(domain.Row); ok {
		if properties, ok := prepared["properties"].(domain.Row); ok {
			properties["preparationPolicy"] = ref("DramaPreparePolicy")
		}
	}
	parameters := []domain.Row{}
	for _, name := range []string{"projectId", "branchId", "targetObjectId", "taskType"} {
		schema := UUIDSchema()
		if name == "taskType" {
			schema = rwfEnum(taskTypes...)
		}
		parameters = append(parameters, domain.Row{"name": name, "in": "query", "required": true, "schema": schema})
	}
	responses := domain.Row{"200": domain.Row{"description": "Current scoped preparation caps and immutable references. No model call, Run, command, quote or approval.", "content": domain.Row{"application/json": domain.Row{"schema": ref("DramaPreparePolicy")}}}}
	for _, status := range []string{"400", "401", "403", "404", "409", "424"} {
		responses[status] = domain.Row{"description": "Invalid scope/task, current access denied, unsupported or stopped configuration. Preserve any draft and original operation identity.", "content": domain.Row{"application/json": domain.Row{"schema": ref("DramaProductionError")}}}
	}
	path := "/runtime/drama-agents/v1/prepare-policy"
	methods, _ := paths[path].(domain.Row)
	if methods == nil {
		methods = domain.Row{}
		paths[path] = methods
	}
	methods["get"] = domain.Row{"summary": "Read current creator preparation policy", "description": "Current production authority and exact target project/branch are checked. Hard ceilings are intersected with the selected fixed definition. The digest binds the current actor/scope/target/task/role/references/limits; it grants no budget or dispatch. A new preparation may send expectedPolicyDigest to reject a configuration change between this read and its original POST. Older prepared receipts preserve their original policy and do not resolve the latest active version. Developer professional prompts and full recipe snapshots are excluded.", "parameters": parameters, "responses": responses, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}}
}
