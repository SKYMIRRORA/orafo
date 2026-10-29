package httpapi

import "orafo/internal/domain"

func registerContactAuthOpenAPI(paths, schemas domain.Row) {
	method := domain.Row{"type": "string", "enum": []string{"email", "phone"}}
	str := domain.Row{"type": "string"}
	boolean := domain.Row{"type": "boolean"}
	integer := domain.Row{"type": "integer", "minimum": 1}
	object := func(props domain.Row, required ...string) domain.Row {
		return domain.Row{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	}
	schemas["ContactLoginMethods"] = object(domain.Row{"password": domain.Row{"type": "boolean", "const": true}, "email": boolean, "phone": boolean}, "password", "email", "phone")
	schemas["ContactLoginSettings"] = object(domain.Row{"revision": integer, "emailEnabled": boolean, "phoneEnabled": boolean, "updatedAt": domain.Row{"type": "string", "format": "date-time"}, "emailReady": boolean, "phoneReady": boolean, "emailReason": str, "phoneReason": str}, "revision", "emailEnabled", "phoneEnabled", "emailReady", "phoneReady", "emailReason", "phoneReason", "updatedAt")
	schemas["ContactCodeReceipt"] = object(domain.Row{"challengeId": domain.Row{"type": "string", "format": "uuid"}, "expiresAt": domain.Row{"type": "string", "format": "date-time"}, "retryAfter": domain.Row{"type": "integer", "const": 60}}, "challengeId", "expiresAt", "retryAfter")
	schemas["VerifiedLoginContact"] = object(domain.Row{"method": method, "address": str, "verifiedAt": domain.Row{"type": "string", "format": "date-time"}}, "method", "address", "verifiedAt")
	verify := object(domain.Row{"challengeId": domain.Row{"type": "string", "format": "uuid"}, "code": domain.Row{"type": "string", "pattern": "^[0-9]{6}$"}}, "challengeId", "code")
	codeInput := object(domain.Row{"method": method, "address": domain.Row{"type": "string", "maxLength": 254}}, "method", "address")
	bindInput := object(domain.Row{"method": method, "address": domain.Row{"type": "string", "maxLength": 254}, "password": domain.Row{"type": "string", "minLength": 1, "maxLength": 72, "writeOnly": true}}, "method", "address", "password")
	password := object(domain.Row{"password": domain.Row{"type": "string", "minLength": 1, "maxLength": 72, "writeOnly": true}}, "password")
	ref := func(name string) domain.Row { return domain.Row{"$ref": "#/components/schemas/" + name} }
	op := func(summary string, public bool, input, output domain.Row) domain.Row {
		security := []domain.Row{{"sessionCookie": []string{}}}
		if public {
			security = []domain.Row{}
		}
		operation := domain.Row{"summary": summary, "security": security, "description": "Email and phone are independent, disabled by default. Only explicitly verified contacts can log in; codes never create or merge accounts. Cookie mutations require CSRF and current browser principal; bearer tokens cannot manage contacts/settings. The server-allowlisted product administrator controls global settings independently from workspace ownership. Responses never contain OTPs/provider secrets. Failed or unknown delivery never retries automatically.", "responses": domain.Row{"200": domain.Row{"description": "Completed requested operation", "content": domain.Row{"application/json": domain.Row{"schema": output}}}, "400": domain.Row{"description": "Invalid request or disabled login method"}, "401": domain.Row{"description": "Invalid, expired, consumed code or missing browser session"}, "403": domain.Row{"description": "Browser/admin/CSRF/origin authority required"}, "409": domain.Row{"description": "Settings revision or unique contact conflict"}, "429": domain.Row{"description": "Persistent identity/source/global limit reached"}, "503": domain.Row{"description": "Sender or database unavailable; do not automatically retry a delivery"}}}
		if input != nil {
			operation["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}
		}
		return operation
	}
	paths["/auth/methods"] = domain.Row{"get": op("Read currently available login methods", true, nil, ref("ContactLoginMethods"))}
	paths["/auth/code/request"] = domain.Row{"post": op("Request login code for an already linked contact", true, codeInput, ref("ContactCodeReceipt"))}
	paths["/auth/code/login"] = domain.Row{"post": op("Consume an original contact challenge and create a session", true, verify, ref("Session"))}
	paths["/auth/login-settings"] = domain.Row{"get": op("Read product-administrator login settings and sender readiness", false, nil, ref("ContactLoginSettings")), "put": op("Save independent login switches with revision check", false, object(domain.Row{"expectedRevision": integer, "emailEnabled": boolean, "phoneEnabled": boolean}, "expectedRevision", "emailEnabled", "phoneEnabled"), ref("ContactLoginSettings"))}
	paths["/auth/contacts"] = domain.Row{"get": op("Read only my verified login contacts", false, nil, object(domain.Row{"items": domain.Row{"type": "array", "items": ref("VerifiedLoginContact")}}, "items")), "post": op("Verify and explicitly bind or replace my login contact", false, verify, ref("VerifiedLoginContact"))}
	paths["/auth/contacts/code"] = domain.Row{"post": op("Reauthenticate password and send a contact binding code", false, bindInput, ref("ContactCodeReceipt"))}
	remove := op("Reauthenticate password and remove my login contact", false, password, object(domain.Row{"removed": domain.Row{"type": "boolean", "const": true}}, "removed"))
	remove["parameters"] = []domain.Row{{"name": "method", "in": "path", "required": true, "schema": method}}
	paths["/auth/contacts/{method}/remove"] = domain.Row{"post": remove}
}
