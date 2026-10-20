package domain

import (
	"encoding/json"
	"regexp"
	"time"
)

type FilmImageReview struct {
	SchemaVersion int      `json:"schemaVersion"`
	TakeID        string   `json:"takeId"`
	AssetID       string   `json:"assetId"`
	SHA256        string   `json:"sha256"`
	SourceDigest  string   `json:"sourceDigest"`
	Decision      string   `json:"decision"`
	Issues        []string `json:"issues"`
	ReviewedAt    string   `json:"reviewedAt"`
}

var filmReviewHash = regexp.MustCompile(`^[a-f0-9]{64}$`)

func ParseFilmImageReviews(value any) ([]FilmImageReview, error) {
	raw, e := json.Marshal(value)
	if e != nil || len(raw) == 0 || raw[0] != '[' {
		return nil, filmInvalid()
	}
	var values []any
	if json.Unmarshal(raw, &values) != nil || len(values) > 32 {
		return nil, filmInvalid()
	}
	result := []FilmImageReview{}
	seen := map[string]bool{}
	for _, value := range values {
		r, e := filmObject(value, []string{"schemaVersion", "takeId", "assetId", "sha256", "sourceDigest", "decision", "issues", "reviewedAt"}, nil)
		if e != nil {
			return nil, e
		}
		if Number(r, "schemaVersion") != 1 || !ValidID(String(r, "takeId")) || !ValidID(String(r, "assetId")) || !filmReviewHash.MatchString(String(r, "sha256")) || !filmReviewHash.MatchString(String(r, "sourceDigest")) {
			return nil, filmInvalid()
		}
		decision := String(r, "decision")
		if decision != "approved" && decision != "rejected" {
			return nil, filmInvalid()
		}
		issues, e := filmStrings(r["issues"], 12, 500)
		if e != nil || decision == "rejected" && len(issues) == 0 {
			return nil, filmInvalid()
		}
		if _, e = time.Parse(time.RFC3339Nano, String(r, "reviewedAt")); e != nil {
			return nil, filmInvalid()
		}
		key := String(r, "takeId") + ":" + String(r, "sourceDigest")
		if seen[key] {
			return nil, filmInvalid()
		}
		seen[key] = true
		result = append(result, FilmImageReview{1, String(r, "takeId"), String(r, "assetId"), String(r, "sha256"), String(r, "sourceDigest"), decision, issues, String(r, "reviewedAt")})
	}
	return result, nil
}
func ValidateFilmImageReviews(value any) error { _, e := ParseFilmImageReviews(value); return e }
