package domain

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
)

var svgLocalURL = regexp.MustCompile(`(?i)url\(\s*#[a-z0-9_.:-]+\s*\)`)

// Opaque original only: no SVG execution, conversion or network resolution.
// A conservative inert subset is accepted for archival download; PNG is required
// for composition. Unsupported SVG is rejected without altering its bytes.
func ValidateBrandSVG(b []byte) error {
	if len(b) == 0 || len(b) > 10<<20 {
		return E("file_too_large", "SVG原件上限10MiB")
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	root, depth, nodes := false, 0, 0
	for {
		t, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return E("unsupported_format", "SVG原件不是有效XML")
		}
		switch v := t.(type) {
		case xml.Directive:
			return E("unsupported_format", "SVG附件不接受DOCTYPE或外部实体")
		case xml.ProcInst:
			if v.Target != "xml" {
				return E("unsupported_format", "SVG附件不接受处理指令")
			}
		case xml.StartElement:
			if root && depth == 0 {
				return E("unsupported_format", "SVG原件只能有一个根元素")
			}
			nodes++
			depth++
			if nodes > 100000 || depth > 128 {
				return E("file_too_large", "SVG结构超出当前附件上限")
			}
			if !root {
				if v.Name.Local != "svg" || v.Name.Space != "http://www.w3.org/2000/svg" {
					return E("unsupported_format", "原件需要SVG根元素及命名空间")
				}
				root = true
			}
			name := strings.ToLower(v.Name.Local)
			if name == "script" || name == "foreignobject" || name == "iframe" || name == "style" {
				return E("unsupported_format", "SVG附件包含当前不接受的活动内容")
			}
			for _, a := range v.Attr {
				k, val := strings.ToLower(a.Name.Local), strings.TrimSpace(a.Value)
				if strings.HasPrefix(k, "on") || k == "style" || k == "href" && !strings.HasPrefix(val, "#") || strings.Contains(strings.ToLower(svgLocalURL.ReplaceAllString(val, "")), "url(") {
					return E("unsupported_format", "SVG附件不接受脚本、外部资源或内联样式")
				}
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(v)) != "" {
				return E("unsupported_format", "SVG根元素外不能有正文")
			}
		}
	}
	if !root || depth != 0 {
		return E("unsupported_format", "SVG原件结构无效")
	}
	return nil
}
