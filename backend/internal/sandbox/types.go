// Package sandbox implements fixed-profile, network-free isolated execution.
// It never executes a guest command on the host and has no runc fallback.
package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

const Profile = "media-inspect-v1"
const MaxInputBytes = 256 << 20
const MaxOutputBytes = 16 << 20
const MaxFramePixels = 32 << 20

// FrameSizeAllowed is the one pixel budget shared by the guest measurement and
// the host recheck. One side may be wider than 16384 when the product still
// fits; a side above the budget is rejected before the multiplication.
func FrameSizeAllowed(width, height int) bool {
	if width < 0 || height < 0 || width > MaxFramePixels || height > MaxFramePixels {
		return false
	}
	return int64(width)*int64(height) <= int64(MaxFramePixels)
}

type InputFile struct {
	AssetID   string `json:"assetId"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
}
type Manifest struct {
	SchemaVersion int         `json:"schemaVersion"`
	Files         []InputFile `json:"files"`
}
type Request struct {
	OperationID  string              `json:"operationId"`
	Manifest     Manifest            `json:"manifest"`
	Profile      string              `json:"profile,omitempty"`
	Program      *PythonProgram      `json:"program,omitempty"`
	Outputs      []PythonOutputSpec  `json:"outputs,omitempty"`
	ContextFiles []PythonContextFile `json:"contextFiles,omitempty"`
}
type Operation struct {
	OperationID        string          `json:"operationId"`
	RequestHash        string          `json:"requestHash"`
	State              string          `json:"state"`
	ProfileDigest      string          `json:"profileDigest"`
	ErrorCode          string          `json:"errorCode,omitempty"`
	Sealed             bool            `json:"sealed"`
	TerminationProven  bool            `json:"terminationProven"`
	Report             json.RawMessage `json:"report,omitempty"`
	ContactSheet       []byte          `json:"contactSheet,omitempty"`
	ReportSHA256       string          `json:"reportSHA256,omitempty"`
	ContactSheetSHA256 string          `json:"contactSheetSHA256,omitempty"`
	DroppedLogBytes    int64           `json:"droppedLogBytes,omitempty"`
	Outputs            []PythonOutput  `json:"outputs,omitempty"`
}

func (o Operation) Terminal() bool {
	return o.State == "succeeded" || o.State == "failed" || o.State == "cancelled" || o.State == "unknown"
}

type Client interface {
	Start(context.Context, Request) (Operation, error)
	Get(context.Context, string) (Operation, error)
	Cancel(context.Context, string) (Operation, error)
}
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func ErrorCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "sandbox_unavailable"
}
func failure(code string) error { return &Error{Code: code, Message: code} }
func Sum(b []byte) string       { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$`)

func ValidateID(s string) bool { return validID.MatchString(s) }
func Validate(r Request) (string, error) {
	if err := validateProfileRequest(r); err != nil {
		return "", err
	}
	if !ValidateID(r.OperationID) || r.Manifest.SchemaVersion != 1 || len(r.Manifest.Files) < 1 || len(r.Manifest.Files) > 16 {
		return "", failure("input_invalid")
	}
	seen := map[string]bool{}
	total := 0
	for _, f := range r.Manifest.Files {
		if !ValidateID(f.AssetID) || seen[f.AssetID] || len(f.Data) == 0 || len(f.Data) > 64<<20 || f.SHA256 != Sum(f.Data) {
			return "", failure("input_invalid")
		}
		seen[f.AssetID] = true
		total += len(f.Data)
		if total > MaxInputBytes {
			return "", failure("resource_exhausted")
		}
		switch f.MediaType {
		case "video/mp4", "video/webm", "audio/wav", "audio/x-wav", "audio/mpeg", "audio/flac", "audio/ogg", "image/png", "image/jpeg":
		default:
			return "", failure("input_invalid")
		}
	}
	b, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("manifest: %w", err)
	}
	return Sum(b), nil
}
