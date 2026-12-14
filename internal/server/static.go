package server

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// Vite's bundles are embedded and immutable for the lifetime of the process.
// Compress once, not on each browser request. Keep the original for range requests.
func compressedBundles(web fs.FS) map[string][]byte {
	bundles := make(map[string][]byte)
	entries, _ := fs.ReadDir(web, "assets")
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	for _, entry := range entries {
		name := "assets/" + entry.Name()
		if entry.IsDir() || (path.Ext(name) != ".js" && path.Ext(name) != ".css") {
			continue
		}
		b, err := fs.ReadFile(web, name)
		if err != nil || len(b) < 1024 {
			continue
		}
		buf.Reset()
		zw.Reset(&buf)
		zw.Write(b)
		zw.Close()
		if buf.Len() < len(b) {
			bundles[name] = bytes.Clone(buf.Bytes())
		}
	}
	return bundles
}

func acceptsGzip(h http.Header) bool {
	for _, value := range h.Values("Accept-Encoding") {
		for item := range strings.SplitSeq(value, ",") {
			coding, params, err := mime.ParseMediaType(item)
			if err != nil || coding != "gzip" {
				continue
			}
			if q, ok := params["q"]; ok {
				weight, err := strconv.ParseFloat(q, 64)
				return err == nil && weight > 0 && weight <= 1
			}
			return true
		}
	}
	return false
}

func staticFiles(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	bundles := compressedBundles(web)
	return http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if b, ok := bundles[name]; ok {
			w.Header().Add("Vary", "Accept-Encoding")
			if r.Header.Get("Range") == "" && acceptsGzip(r.Header) {
				w.Header().Set("Content-Encoding", "gzip")
				http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
				return
			}
		}
		files.ServeHTTP(w, r)
	}))
}
