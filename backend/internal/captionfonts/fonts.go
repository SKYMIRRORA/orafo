// Package captionfonts owns the fixed, licensed fonts for version1 caption styles.
package captionfonts

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"unicode"
)

//go:embed assets/*.ttf assets/*.txt assets/manifest.json
var files embed.FS

type Info struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Family  string   `json:"family"`
	File    string   `json:"file"`
	SHA256  string   `json:"sha256"`
	Ranges  [][2]int `json:"ranges,omitempty"`
	Source  string   `json:"source"`
	License string   `json:"license"`
}

var infos []Info
var cacheMu sync.Mutex

func init() {
	b, e := files.ReadFile("assets/manifest.json")
	if e != nil {
		panic(e)
	}
	if e = json.Unmarshal(b, &infos); e != nil {
		panic(e)
	}
}
func List() []Info {
	out := make([]Info, len(infos))
	copy(out, infos)
	for i := range out {
		out[i].Ranges = nil
	}
	return out
}
func Lookup(id string) (Info, error) {
	for _, v := range infos {
		if v.ID == id {
			return v, nil
		}
	}
	return Info{}, domain.E("caption_font_unavailable", "当前没有此固定字幕字体")
}
func CheckText(id, text string) error {
	info, e := Lookup(id)
	if e != nil {
		return e
	}
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		n := sort.Search(len(info.Ranges), func(i int) bool { return info.Ranges[i][1] >= int(r) })
		if n >= len(info.Ranges) || info.Ranges[n][0] > int(r) {
			e := domain.E("caption_glyph_unavailable", fmt.Sprintf("所选字体不包含字符 %s（U+%04X），请核对文字或更换可用字体；不会自动替换字形", string(r), r))
			e.Details = domain.Row{"fontId": id, "codePoint": int(r)}
			return e
		}
	}
	return nil
}
func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// Resolve verifies the exact pinned file before libass is allowed to use it.
// An explicit font-directory override never falls back to the system fonts.
func Resolve(id string) (Info, string, error) {
	info, e := Lookup(id)
	if e != nil {
		return info, "", e
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	dir := os.Getenv("ORAFO_CAPTION_FONTS_DIR")
	if dir != "" {
		path := filepath.Join(dir, info.File)
		b, e := os.ReadFile(path)
		if e != nil || sum(b) != info.SHA256 {
			return info, "", domain.E("caption_font_unavailable", "所选固定字体缺失或校验失败，不能渲染；不会回退系统字体")
		}
		return info, path, nil
	}
	base, e := os.UserCacheDir()
	if e != nil {
		return info, "", e
	}
	dir = filepath.Join(base, "orafo", "caption-fonts", info.SHA256)
	path := filepath.Join(dir, info.File)
	if b, e := os.ReadFile(path); e == nil && sum(b) == info.SHA256 {
		return info, path, nil
	}
	b, e := files.ReadFile("assets/" + info.File)
	if e != nil || sum(b) != info.SHA256 {
		return info, "", domain.E("caption_font_unavailable", "固定字体包校验失败")
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return info, "", e
	}
	temp, e := os.CreateTemp(dir, "font-*")
	if e != nil {
		return info, "", e
	}
	tmp := temp.Name()
	defer os.Remove(tmp)
	if _, e = temp.Write(b); e != nil {
		temp.Close()
		return info, "", e
	}
	if e = temp.Close(); e != nil {
		return info, "", e
	}
	if e = os.Rename(tmp, path); e != nil {
		existing, readErr := os.ReadFile(path)
		if readErr != nil || sum(existing) != info.SHA256 {
			return info, "", e
		}
	}
	return info, path, nil
}
