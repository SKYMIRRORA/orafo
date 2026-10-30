package httpapi

import (
	"fmt"

	"orafo/internal/domain"
)

// JSON Schema string lengths count Unicode code points. The authentication
// handlers and bcrypt limit the original UTF-8 bytes, without normalization.
func passwordByteSchema(minimum int) domain.Row {
	return domain.Row{
		"type": "string", "format": "password", "writeOnly": true,
		"minLength": 1, "maxLength": 72,
		"x-orafo-min-utf8-bytes": minimum, "x-orafo-max-utf8-bytes": 72,
		"description": fmt.Sprintf("Password must contain %d–72 UTF-8 bytes; do not trim or normalize it.", minimum),
	}
}
