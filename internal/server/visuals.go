package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"
)

// A visual is an explicit authoring protocol, not HTML detection. Compile it once
// at send time. Old messages, system cards, quotes and forwarded text stay inert.
// Only the short marker reaches mention/wake processing, notifications and search.
type messageVisual struct {
	Marker      string `json:"marker"`
	Title       string `json:"title,omitempty"`
	Mode        string `json:"mode,omitempty"`
	HTML        string `json:"html,omitempty"`
	JSX         string `json:"jsx,omitempty"`
	Checked     bool   `json:"checked,omitempty"`
	OriginalJSX string `json:"originalJsx,omitempty"`
	Repairs     int    `json:"repairs,omitempty"`
	File        string `json:"file,omitempty"`
}

const (
	visualStart = "\ue200visualize\ue202"
	visualEnd   = "\ue201"
	maxVisuals  = 8
)

// A reference names an attachment on this exact message, never a URL, file
// capability, or server path. The listener may supply Windows or POSIX paths.
func visualOptions(raw string, reference bool) (messageVisual, bool) {
	var opts struct {
		Title, Mode, Path string
		Checked           bool
	}
	if raw != "" && (!strings.HasPrefix(raw, "{") || json.Unmarshal([]byte(raw), &opts) != nil) {
		return messageVisual{}, false
	}
	if (opts.Mode != "" && opts.Mode != "wide") || utf8.RuneCountInString(opts.Title) > 120 ||
		strings.ContainsAny(opts.Title, "\r\n\x00") || reference != (opts.Path != "") {
		return messageVisual{}, false
	}
	v := messageVisual{Title: strings.TrimSpace(opts.Title), Mode: opts.Mode, Checked: opts.Checked}
	if reference {
		if v.Checked {
			return messageVisual{}, false
		}
		v.File = path.Base(strings.ReplaceAll(opts.Path, "\\", "/"))
		if !strings.EqualFold(path.Ext(v.File), ".html") || strings.ContainsAny(opts.Path, "\r\n\x00") {
			return messageVisual{}, false
		}
	}
	return v, true
}

// Walk complete, unindented blocks. Respect longer example fences and ordinary
// Markdown code fences. The return value is the text for routing and push.
// Keep invalid or unfinished blocks readable, but never wake someone from JS.
func (s *Server) compileVisuals(req *sendReq) string {
	if !strings.Contains(req.Text, "visualize") && !strings.Contains(req.Text, "pichat-ui") {
		return req.Text
	}
	lines := strings.Split(strings.ReplaceAll(req.Text, "\r\n", "\n"), "\n")
	var visuals []messageVisual
	var out, routing []string
	start, number := 0, 0
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " \t")
		var v messageVisual
		var ok bool
		first := i
		if strings.HasPrefix(line, visualStart) {
			if strings.HasSuffix(line, visualEnd) {
				v, ok = visualOptions(line[len(visualStart):len(line)-len(visualEnd)], true)
			}
		} else {
			trimmed := strings.TrimLeft(line, " ")
			if len(line)-len(trimmed) > 3 || !(strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
				continue
			}
			char := trimmed[:1]
			rest := strings.TrimLeft(trimmed, char)
			fence := trimmed[:len(trimmed)-len(rest)]
			for i++; i < len(lines); i++ {
				end := strings.TrimSpace(lines[i])
				if strings.HasPrefix(end, fence) && strings.Trim(end, char) == "" {
					break
				}
			}
			kind, options, _ := strings.Cut(rest, " ")
			if trimmed != line || fence != "```" || (kind != "pichat-visualize" && kind != "visualize" && kind != "pichat-ui") {
				continue
			}
			if i < len(lines) {
				v, ok = visualOptions(strings.TrimSpace(options), false)
				src := strings.Join(lines[first+1:i], "\n")
				ok = ok && strings.TrimSpace(src) != ""
				// Keep JSX separate so an older browser cannot interpret code
				// or a quoted closing tag as ordinary executable HTML.
				if kind == "pichat-ui" {
					v.JSX = src
				} else {
					ok = ok && !v.Checked
					v.HTML = src
				}
			}
		}
		out = append(out, lines[start:first]...)
		routing = append(routing, lines[start:first]...)
		start = min(i+1, len(lines))
		if !ok || req.Response != "" || len(visuals) >= maxVisuals {
			out = append(out, lines[first:start]...)
			routing = append(routing, "[...]")
			continue
		}
		for {
			number++
			v.Marker = s.t("[交互视图 %d]", number)
			if !strings.Contains(req.Text, v.Marker) {
				break
			}
		}
		out = append(out, v.Marker)
		routing = append(routing, v.Marker)
		repairVisual(&v)
		visuals = append(visuals, v)
	}
	if len(visuals) != 0 {
		// An agent may also return its already posted send_message as CLI output.
		// Compare the original reply exactly without storing a second copy of its HTML.
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(req.Text))))
		req.Text = strings.Join(append(out, lines[start:]...), "\n")
		req.meta = obj{"type": "visual", "visuals": visuals, "sourceDigest": digest}
	}
	if start == 0 {
		return req.Text
	}
	return strings.Join(append(routing, lines[start:]...), "\n")
}

// The only embeddable document. It has no data or app code and runs in an
// opaque origin. Its nested srcdoc inherits the same restrictive CSP. Do not
// put unsafe-inline on the main application or any other static resource.
func (s *Server) visualFrame(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.assets.Web, "visualize.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("X-DNS-Prefetch-Control", "off")
	h.Set("Content-Security-Policy", "sandbox allow-scripts; frame-ancestors 'self'; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'none'; frame-src 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), display-capture=(), clipboard-read=(), clipboard-write=(), payment=(), usb=(), serial=(), fullscreen=()")
	w.Write(b)
}
