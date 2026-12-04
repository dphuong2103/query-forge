package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSafeFetcherBlocksSSRFTargets(t *testing.T) {
	f := NewSafeFetcher()
	blocked := []string{
		"http://127.0.0.1:8080/healthz",
		"http://localhost:8080/healthz",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/admin",
		"http://192.168.1.1/",
		"http://100.64.0.1/",
		"file:///etc/passwd",
	}
	for _, u := range blocked {
		if _, err := f.Fetch(context.Background(), u); err == nil {
			t.Fatalf("expected SSRF block for %q, but Fetch succeeded", u)
		}
	}
}

func TestSafeFetcherExtractsAndFramesContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>Official SPF Docs</title><script>alert(1)</script></head><body><h1>Set up SPF</h1><p>Add v=spf1 include:_spf.google.com ~all</p></body></html>`))
	}))
	defer srv.Close()

	f := &SafeFetcher{AllowLoopback: true}
	res, err := f.Fetch(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if res.Title != "Official SPF Docs" {
		t.Fatalf("unexpected title %q", res.Title)
	}
	if strings.Contains(res.ExtractedText, "alert(1)") {
		t.Fatal("expected script content stripped")
	}
	framed := FrameUntrustedContent(res.URL, res.ExtractedText)
	if !strings.Contains(framed, "<UNTRUSTED_EXTERNAL_SOURCE") || !strings.Contains(framed, "v=spf1") {
		t.Fatalf("unexpected framed text: %s", framed)
	}
}
