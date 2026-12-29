package server

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"pichat/internal/store"
)

// A checked view is reconciled in the original author's send. No event from an
// iframe, device, history read or forwarded message can start a run. Only store
// a correction when the parser can prove it refers to an actual built-in tag.
// Never evaluate the program here, load a file or call out to a model.
type visualParser struct {
	options api.TransformOptions
	id      string
}

var (
	visualTag  = regexp.MustCompile(`<([A-Z][a-zA-Z0-9]*)\b(?:[^<>"']|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')*/>`)
	numberProp = regexp.MustCompile(`^(?:0|[1-9]\d*)(?:\.\d+)?(?:\s|/?>)`)
	tailNumber = regexp.MustCompile(`\s(?:min|max|step|digits|value|limit)\s*=\s*$`)
	lastText   = regexp.MustCompile(`^(?:function\s+App\(\)\s*\{\s*return[ \t]+)?<Text>[^{}<>\n]+$`)
	// Only advance past simple, fully delimited attributes. A name in a
	// label, JS expression or object key is never a JSX property to fix.
	plainAttr    = regexp.MustCompile(`^\s+([a-zA-Z_]\w*)\s*=\s*(?:"[^"]*"|'[^']*'|\{(?:[^{}"'/\x60]|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')*\})`)
	attrName     = regexp.MustCompile(`^\s+([a-zA-Z_]\w*)\s*=`)
	singleString = regexp.MustCompile(`"([^"\\]|\\.)*"|'[^'\\\r\n]*'`)
	tableColumns = regexp.MustCompile(`(?s)^<Table\s+(?:caption=(?:"[^"\\]*"|'[^'\\]*')\s+)?(data|columns)\s*=\s*\{\s*(\[.*?\])\s*\}\s+(data|columns)\s*=\s*\{\s*(\[.*?\])\s*\}\s*/>$`)
	jsWords      = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|[a-zA-Z_]\w*\s*:`)
	columnKey    = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,48}$`)
)

var visualNames = []string{"Metric", "NumberInput", "Table", "Select", "Segmented", "Slider", "GeoMap"}

// Only casing and one adjacent transposition. Do not infer a semantic
// substitution, e.g. Income -> Profit, or add missing data or units.
func spelling(a, b string) bool {
	if len(a) != len(b) || a == b {
		return false
	}
	if strings.EqualFold(a, b) {
		return true
	}
	if len(a) < 4 {
		return false
	}
	for i := 0; i < len(a)-1; i++ {
		if a[i] != b[i] {
			return a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
		}
	}
	return false
}

func checkedName(name string) string {
	for _, builtin := range visualNames {
		if name == builtin || spelling(name, builtin) {
			return builtin
		}
	}
	return ""
}

func newVisualParser(src string) visualParser {
	// A fresh marker and Define make the generated calls distinguishable
	// even from code containing helper functions, quoted JSX and comments.
	id := store.NewID("__pc")
	bindings := map[string]string{}
	for _, tag := range visualTag.FindAllStringSubmatch(src, 32) {
		if known := checkedName(tag[1]); known != "" {
			bindings[tag[1]] = id + "." + tag[1]
			bindings[known] = id + "." + known
		}
	}
	return visualParser{api.TransformOptions{
		Loader: api.LoaderJSX, JSXFactory: id, Define: bindings,
		LogLevel: api.LogLevelSilent, MinifyWhitespace: true, Charset: api.CharsetUTF8,
	}, id}
}

func (p visualParser) parse(src string) (string, *api.Message) {
	r := api.Transform(src, p.options)
	if len(r.Errors) > 0 {
		return "", &r.Errors[0]
	}
	return strings.TrimSuffix(strings.TrimSpace(string(r.Code)), ";"), nil
}

// Restrict syntax recovery to an editor's unambiguous closing tag or the
// braces around a literal number. The proposed program must parse again.
func syntaxFix(src string, fault *api.Message) string {
	l := fault.Location
	if l == nil {
		return ""
	}
	if l.Suggestion == "</Text>" && lastText.MatchString(src) {
		if strings.HasPrefix(src, "function") {
			return src + "</Text>}"
		}
		return src + "</Text>"
	}
	lines := strings.Split(src, "\n")
	if l.Line < 1 || l.Line > len(lines) || lines[l.Line-1] != l.LineText || l.Column < 0 || l.Column > len(l.LineText) {
		return ""
	}
	left, right := l.LineText[:l.Column], l.LineText[l.Column:]
	if strings.HasSuffix(left, "</") && l.Length > 0 && l.Length <= len(right) && strings.HasPrefix(fault.Text, "Unexpected closing ") {
		if name := l.Suggestion; (name == "Text" || name == "Stack" || name == "Grid" || name == "Note") && spelling(right[:l.Length], name) {
			lines[l.Line-1] = left + name + right[l.Length:]
			return strings.Join(lines, "\n")
		}
	}
	if l.Suggestion == "{" && tailNumber.MatchString(left) {
		n := strings.TrimRight(numberProp.FindString(right), " \t\r\n/>")
		start := strings.LastIndex(left, "<")
		if n != "" && start >= 0 {
			lines[l.Line-1] = left + "{" + n + "}" + right[len(n):]
			if match := visualTag.FindStringSubmatch(lines[l.Line-1][start:]); len(match) > 1 && checkedName(match[1]) != "" {
				return strings.Join(lines, "\n")
			}
		}
	}
	return ""
}

// Accept simple single-quoted literals for checking too. Decode only a
// scratch copy. Escaped JS strings that are not valid JSON are left alone.
func jsonStrings(raw string) string {
	return singleString.ReplaceAllStringFunc(raw, func(token string) string {
		if token[0] != '"' {
			return mustJSON(token[1 : len(token)-1])
		}
		return token
	})
}

// A flat, literal table can name its existing fields. Require every row
// to have exactly the advertised columns, apart from one mistaken key.
// No renderers, computed keys, hidden fields, relabelling or conversions.
func fixColumns(tag string) string {
	m := tableColumns.FindStringSubmatchIndex(tag)
	if m == nil || tag[m[2]:m[3]] == tag[m[6]:m[7]] {
		return ""
	}
	start, end, from, to := m[4], m[5], m[8], m[9]
	if tag[m[2]:m[3]] == "columns" {
		start, end, from, to = from, to, start, end
	}
	var columns []string
	var rows []map[string]any
	data := jsWords.ReplaceAllStringFunc(jsonStrings(tag[start:end]), func(token string) string {
		if token[0] == '"' {
			return token
		}
		return `"` + strings.TrimSpace(token[:len(token)-1]) + `":`
	})
	raw := tag[from:to]
	if json.Unmarshal([]byte(data), &rows) != nil || len(rows) == 0 || json.Unmarshal([]byte(jsonStrings(raw)), &columns) != nil || len(columns) == 0 || len(columns) > 64 {
		return ""
	}
	unused := map[string]bool{}
	for k := range rows[0] {
		if !columnKey.MatchString(k) || k == "constructor" || k == "prototype" {
			return ""
		}
		unused[k] = true
	}
	for _, row := range rows {
		if len(row) != len(columns) {
			return ""
		}
		for k, v := range row {
			if !unused[k] {
				return ""
			}
			switch v.(type) {
			case map[string]any, []any:
				return ""
			}
		}
	}
	missing := ""
	seen := map[string]bool{}
	for _, key := range columns {
		if !columnKey.MatchString(key) || seen[key] {
			return ""
		}
		seen[key] = true
		if !unused[key] {
			if missing != "" {
				return ""
			}
			missing = key
		}
		delete(unused, key)
	}
	if missing == "" || len(unused) != 1 {
		return ""
	}
	for key := range unused {
		if !(spelling(missing, key) || missing == "distance" && key == "km") {
			return ""
		}
		for _, quote := range []string{`"`, `'`} {
			replaced := strings.Replace(raw, quote+missing+quote, quote+key+quote, 1)
			if replaced != raw {
				return tag[:from] + replaced + tag[to:]
			}
		}
	}
	return ""
}

func fixTag(tag, name string) string {
	known := checkedName(name)
	if known == "" {
		return ""
	}
	if name != known {
		return "<" + known + tag[len(name)+1:]
	}
	if !strings.Contains(tag, "...") {
		props := []string{"label", "value"}
		switch name {
		case "Table":
			props = []string{"data", "columns", "caption"}
		case "GeoMap":
			props = []string{"data", "label", "value"}
		case "Select", "Segmented":
			props = append(props, "options")
		case "Metric":
			props = append(props, "unit", "digits")
		}
		for pos := len(name) + 1; pos < len(tag); {
			m := attrName.FindStringSubmatchIndex(tag[pos:])
			if m == nil {
				break
			}
			for _, key := range props {
				if spelling(tag[pos+m[2]:pos+m[3]], key) && !strings.Contains(tag, key) {
					return tag[:pos+m[2]] + key + tag[pos+m[3]:]
				}
			}
			part := plainAttr.FindStringIndex(tag[pos:])
			if part == nil {
				break
			}
			pos += part[1]
		}
	}
	if name == "Table" {
		return fixColumns(tag)
	}
	return ""
}

// Check the normalized, unbound factory call before AND after the edit.
// If this touches a comment, string, local component, member access, or
// anything outside that exact JSX node, the comparison fails closed.
func (p visualParser) fixComponent(src, code string) (string, string) {
	for _, m := range visualTag.FindAllStringSubmatchIndex(src, 32) {
		tag, name := src[m[0]:m[1]], src[m[2]:m[3]]
		next := fixTag(tag, name)
		if next == "" {
			continue
		}
		from, _ := p.parse(tag)
		to, _ := p.parse(next)
		call := p.id + "(" + p.id + "."
		if !strings.HasPrefix(from, call+name+",") || !strings.HasPrefix(to, call+checkedName(name)+",") || !strings.Contains(code, from) {
			return "", ""
		}
		proposed := src[:m[0]] + next + src[m[1]:]
		after, err := p.parse(proposed)
		if err != nil || after != strings.Replace(code, from, to, 1) {
			return "", ""
		}
		return proposed, after
	}
	return "", ""
}

func repairVisual(v *messageVisual) {
	if !v.Checked || v.JSX == "" || v.OriginalJSX != "" || len(v.JSX) > 40000 || strings.Contains(v.JSX, "@jsx") {
		return
	}
	src := v.JSX
	p := newVisualParser(src)
	code, err := p.parse(src)
	for attempt := 0; attempt < 2; attempt++ {
		var next string
		if err != nil {
			next = syntaxFix(src, err)
			if next == "" {
				break
			}
			code, err = p.parse(next)
			if err != nil {
				break
			}
		} else {
			next, code = p.fixComponent(src, code)
			if next == "" {
				break
			}
		}
		src = next
		v.Repairs++
	}
	if v.Repairs > 0 {
		v.OriginalJSX, v.JSX = v.JSX, src
	}
}
