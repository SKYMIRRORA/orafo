package domain

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const ScriptFileMaxBytes = 1000000

type ScriptFileSource struct {
	AssetID  string `json:"assetId"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	Encoding string `json:"encoding"`
	BOM      bool   `json:"bom"`
	Format   string `json:"format"`
}
type ScriptFilePreview struct {
	Source    ScriptFileSource `json:"source"`
	Text      string           `json:"text"`
	Document  ScriptDocument   `json:"document"`
	RawBlocks int              `json:"rawBlocks"`
}

// DecodeScriptFile never repairs invalid bytes. The caller retains the original
// byte stream in Asset; Text is UTF-8 with only the optional initial BOM removed.
func DecodeScriptFile(body []byte, name, namespace string) (ScriptFilePreview, error) {
	v := ScriptFilePreview{}
	if !ValidID(namespace) {
		return v, E("invalid_argument", "预览剧本身份无效")
	}
	if len(body) == 0 || len(body) > ScriptFileMaxBytes {
		return v, E("file_too_large", "文稿文件需为1至1,000,000字节")
	}
	if name == "" || len(name) > 300 || filepath.Base(strings.ReplaceAll(name, "\\", "/")) != name {
		return v, E("invalid_argument", "原文件名称无效")
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".txt" && ext != ".fountain" {
		return v, E("unsupported_format", "当前仅支持TXT与Fountain文稿")
	}
	v.Source = ScriptFileSource{Name: name, Size: int64(len(body)), SHA256: ScriptHash(string(body)), Encoding: "UTF-8", BOM: bytes.HasPrefix(body, []byte{0xef, 0xbb, 0xbf}), Format: strings.TrimPrefix(ext, ".")}
	if v.Source.BOM {
		body = body[3:]
	}
	if !utf8.Valid(body) {
		return v, E("invalid_encoding", "无法按UTF-8读取。请在原工具中另存为UTF-8后重新选择")
	}
	if bytes.IndexByte(body, 0) >= 0 {
		return v, E("invalid_encoding", "文件含NUL字节，不能作为UTF-8文稿导入")
	}
	v.Text = string(body)
	v.Document = ParseScriptFileDocument(v.Text, ext == ".fountain", namespace)
	if len(v.Document.Blocks) == 0 {
		return v, E("empty_script", "文件没有可建立的正文，原文件未提交")
	}
	if e := ValidateScript(v.Document); e != nil {
		return v, e
	}
	for _, b := range v.Document.Blocks {
		if b.Kind == "raw" {
			v.RawBlocks++
		}
	}
	return v, nil
}

var fountainNumber = regexp.MustCompile(`\s+#([A-Za-z0-9.-]+)#\s*$`)

func fountainUnescape(s string) string {
	var out strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if r[i] == '\\' && i+1 < len(r) && strings.ContainsRune(`\*_`, r[i+1]) {
			i++
		}
		out.WriteRune(r[i])
	}
	return out.String()
}
func fountainEscape(s string) string {
	var out strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\*_`, r) {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}
	return out.String()
}
func ParseScriptFileDocument(text string, fountain bool, namespace string) ScriptDocument {
	if fountain {
		text = strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	}
	d := ParseScript(text, fountain)
	// Only new file imports use semantic text. Existing aggregate blocks and the
	// older preview parser are not rewritten or assigned different identities.
	if fountain {
		for i := range d.Blocks {
			b := &d.Blocks[i]
			switch b.Kind {
			case "scene":
				t := strings.TrimSpace(b.Text)
				if strings.ContainsAny(t, "\r\n") {
					b.Kind = "raw"
					continue
				}
				if strings.HasPrefix(t, ".") {
					next, _ := utf8.DecodeRuneInString(t[1:])
					if !unicode.IsLetter(next) && !unicode.IsDigit(next) {
						b.Kind = "raw"
						continue
					}
					t = t[1:]
				}
				if found := fountainNumber.FindStringSubmatch(t); len(found) > 0 {
					for j := range d.Scenes {
						if d.Scenes[j].HeadingBlockID == b.ID {
							d.Scenes[j].Number = found[1]
						}
					}
					t = fountainNumber.ReplaceAllString(t, "")
				}
				b.Text = fountainUnescape(t)
			case "action":
				b.Text = fountainUnescape(strings.TrimPrefix(b.Text, "!"))
			case "transition":
				b.Text = fountainUnescape(strings.TrimPrefix(strings.TrimSpace(b.Text), ">"))
			case "character", "dialogue", "parenthetical":
				b.Text = fountainUnescape(b.Text)
			}
		}
		// Ambiguous multi-line headings are raw and cannot create a phantom scene.
		valid := map[string]bool{}
		scenes := d.Scenes[:0]
		for _, s := range d.Scenes {
			for _, b := range d.Blocks {
				if b.ID == s.HeadingBlockID && b.Kind == "scene" {
					scenes = append(scenes, s)
					valid[s.ID] = true
				}
			}
		}
		d.Scenes = scenes
		for i := range d.Blocks {
			if !valid[d.Blocks[i].SceneID] {
				d.Blocks[i].SceneID = ""
			}
		}
	}
	ids := map[string]string{}
	space := uuid.MustParse(namespace)
	for i, b := range d.Blocks {
		ids[b.ID] = uuid.NewSHA1(space, []byte(fmt.Sprintf("block:%d", i))).String()
	}
	for i, s := range d.Scenes {
		ids[s.ID] = uuid.NewSHA1(space, []byte(fmt.Sprintf("scene:%d", i))).String()
	}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		b.ID = ids[b.ID]
		b.SceneID = ids[b.SceneID]
		b.CueBlockID = ids[b.CueBlockID]
	}
	for i := range d.Scenes {
		s := &d.Scenes[i]
		s.ID = ids[s.ID]
		s.HeadingBlockID = ids[s.HeadingBlockID]
	}
	return d
}

type ScriptExportIssue struct {
	BlockID     string `json:"blockId"`
	BlockNumber int    `json:"blockNumber"`
	Message     string `json:"message"`
	Blocking    bool   `json:"blocking"`
}
type ScriptFountainExport struct {
	Text      string              `json:"text"`
	Issues    []ScriptExportIssue `json:"issues"`
	CanExport bool                `json:"canExport"`
}

// ExportScriptFountain deliberately supports a checked subset. It never hides
// unsupported text in comments or quietly drops a block to produce a valid file.
func ExportScriptFountain(d ScriptDocument) ScriptFountainExport {
	v := ScriptFountainExport{Issues: []ScriptExportIssue{}, CanExport: true}
	parts := []string{}
	cue := ""
	issue := func(i int, message string, blocking bool) {
		v.Issues = append(v.Issues, ScriptExportIssue{d.Blocks[i].ID, i + 1, message, blocking})
		if blocking {
			v.CanExport = false
		}
	}
	for i, b := range d.Blocks {
		t := strings.ReplaceAll(b.Text, "\r\n", "\n")
		if strings.TrimSpace(t) == "" {
			issue(i, "空块不能保证Fountain结构保真，请补充正文或导出纯文本", true)
		}
		if strings.Contains(t, "[[") || strings.Contains(t, "]]") || strings.Contains(t, "/*") || strings.Contains(t, "*/") {
			issue(i, "包含当前未支持的Fountain注释语法，请核对或导出纯文本", true)
		}
		if b.Kind != "action" && b.Kind != "raw" && strings.ContainsAny(t, "\r\n") {
			issue(i, "此元素包含多行，当前不能保证人物/对白边界保真", true)
		}
		escaped := fountainEscape(t)
		switch b.Kind {
		case "scene":
			cue = ""
			first, _ := utf8.DecodeRuneInString(t)
			if !unicode.IsLetter(first) && !unicode.IsDigit(first) {
				issue(i, "场次正文以标点或空白开头，请核对旧语法标记后再导出Fountain", true)
			}
			number := ""
			for _, s := range d.Scenes {
				if s.ID == b.SceneID {
					number = s.Number
				}
			}
			if !regexp.MustCompile(`^[A-Za-z0-9.-]+$`).MatchString(number) {
				issue(i, "显示场号不在Fountain可保留的字母、数字、点和横线范围", true)
			}
			parts = append(parts, "."+escaped+" #"+number+"#")
		case "action", "raw":
			cue = ""
			if b.Kind == "raw" {
				issue(i, "此原文块将作为动作文字导出；文字保留，原文分类不会随Fountain保存", false)
			}
			if strings.Contains(t, "\n\n") {
				issue(i, "块内空段会被Fountain重新分段，内部块身份不导出", false)
			}
			for j, line := range strings.Split(t, "\n") {
				if j > 0 && len(strings.TrimSpace(line)) > 0 && strings.ContainsRune("#~@>=.", []rune(strings.TrimSpace(line))[0]) {
					issue(i, "续行以Fountain结构符号开头，当前不能保证逐字排版，请导出纯文本", true)
					break
				}
			}
			parts = append(parts, "!"+escaped)
		case "character":
			cue = b.ID
			if strings.HasSuffix(strings.TrimSpace(t), "^") {
				issue(i, "当前不支持双对白标记，请核对人物文字", true)
			}
			if i+1 >= len(d.Blocks) || (d.Blocks[i+1].Kind != "dialogue" && d.Blocks[i+1].Kind != "parenthetical") || d.Blocks[i+1].CueBlockID != b.ID {
				issue(i, "人物块后没有连续关联的对白或括注", true)
			}
			parts = append(parts, "@"+escaped)
		case "dialogue", "parenthetical":
			if cue == "" || b.CueBlockID != cue || len(parts) == 0 {
				issue(i, "孤立对白或括注，需要关联前面连续的人物块", true)
				parts = append(parts, escaped)
				continue
			}
			paren := strings.HasPrefix(strings.TrimSpace(t), "(") && strings.HasSuffix(strings.TrimSpace(t), ")")
			if b.Kind == "parenthetical" && !paren || b.Kind == "dialogue" && paren {
				issue(i, "括号会改变对白或括注类型，请先核对当前块", true)
			}
			parts[len(parts)-1] += "\n" + escaped
		case "transition":
			cue = ""
			if strings.HasSuffix(strings.TrimSpace(t), "<") {
				issue(i, "结尾小于号会被解释为居中文字，请先核对", true)
			}
			parts = append(parts, ">"+escaped)
		}
	}
	v.Text = strings.Join(parts, "\n\n") + "\n"
	return v
}
