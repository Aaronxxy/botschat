package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaticBundleEncoding(t *testing.T) {
	body := bytes.Repeat([]byte("/* hello */\n"), 1000)
	files := staticFiles(fstest.MapFS{
		"assets/app-hash.js":  {Data: body},
		"assets/app-hash.css": {Data: body},
		"sw.js":               {Data: body},
	})
	for _, tc := range []struct {
		path, accept, interval string
		compressed             bool
	}{
		{"/static/assets/app-hash.js", "gzip, deflate, br", "", true},
		{"/static/assets/app-hash.css", "br, GZip;q=0.8", "", true},
		{"/static/assets/app-hash.js", "gzip;q=0, br", "", false},
		{"/static/assets/app-hash.js", "notgzip", "", false},
		{"/static/assets/app-hash.js", "", "", false},
		{"/static/assets/app-hash.js", "gzip", "bytes=1-3", false},
		{"/static/sw.js", "gzip", "", false},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.Header.Set("Accept-Encoding", tc.accept)
		if tc.interval != "" {
			r.Header.Set("Range", tc.interval)
		}
		w := httptest.NewRecorder()
		files.ServeHTTP(w, r)
		h := w.Header()
		if (h.Get("Content-Encoding") == "gzip") != tc.compressed {
			t.Errorf("%+v: encoding %q", tc, h.Get("Content-Encoding"))
		}
		if strings.HasPrefix(tc.path, "/static/assets/") && (!strings.Contains(h.Get("Vary"), "Accept-Encoding") || !strings.Contains(h.Get("Cache-Control"), "immutable")) {
			t.Errorf("%+v: cache headers %v", tc, h)
		}
		var reader io.Reader = w.Body
		if tc.compressed {
			if w.Body.Len() >= len(body)/2 {
				t.Errorf("no transfer savings: %d", w.Body.Len())
				continue
			}
			gz, err := gzip.NewReader(reader)
			if err != nil {
				t.Fatal(err)
			}
			defer gz.Close()
			reader = gz
			if !strings.Contains(h.Get("Content-Type"), "javascript") && !strings.Contains(h.Get("Content-Type"), "text/css") {
				t.Errorf("wrong type: %v", h)
			}
		}
		want, status := body, http.StatusOK
		if tc.interval != "" {
			want, status = body[1:4], http.StatusPartialContent
		}
		if got, err := io.ReadAll(reader); err != nil || !bytes.Equal(got, want) || w.Code != status {
			t.Errorf("%+v: status %d body %d err %v", tc, w.Code, len(got), err)
		}
	}
}
