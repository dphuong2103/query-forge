package discovery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStackExchangeAdapterCollect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"question_id":1842910,"title":"Why do emails from custom domain go to Gmail spam?","link":"https://superuser.com/questions/1842910","score":42,"view_count":9200,"tags":["spf","dkim"]}]}`))
	}))
	defer srv.Close()

	adapter := &StackExchangeAdapter{BaseURL: srv.URL, Client: srv.Client()}
	items, err := adapter.Collect(context.Background(), map[string]any{"sites": []string{"superuser"}, "tags": []string{"spf"}})
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	if len(items) != 1 || items[0].ExternalID != "se_superuser_1842910" {
		t.Fatalf("unexpected items: %+v", items)
	}
	if !strings.Contains(items[0].LicenseTag, "CC BY-SA") {
		t.Fatalf("expected CC BY-SA license tag, got %q", items[0].LicenseTag)
	}
}

func TestGitHubAdapterStripsPRsAndPII(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":101,"html_url":"https://github.com/n8n-io/n8n/issues/101","title":"Webhook timeout behind Nginx","comments":14,"user":{"login":"secret_user"},"reactions":{"total_count":22}},
			{"id":102,"html_url":"https://github.com/n8n-io/n8n/pull/102","title":"Fix typo","comments":1,"pull_request":{}}
		]`))
	}))
	defer srv.Close()

	adapter := &GitHubAdapter{BaseURL: srv.URL, Client: srv.Client()}
	items, err := adapter.Collect(context.Background(), map[string]any{"repos": []string{"n8n-io/n8n"}})
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	if len(items) != 1 || items[0].ExternalID != "gh_101" {
		t.Fatalf("expected 1 issue (PR skipped), got %+v", items)
	}
	if _, hasUser := items[0].Engagement["user"]; hasUser {
		t.Fatal("expected author PII to be absent")
	}
}

func TestYouTubeAdapterStripsPIIAndSets30DayExpiry(t *testing.T) {
	fixedNow := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"cmt_1","snippet":{"topLevelComment":{"snippet":{"authorDisplayName":"Nguyen Van A","textDisplay":"Làm sao cấu hình DMARC trên Cloudflare để không vào spam?","likeCount":18}}}}]}`))
	}))
	defer srv.Close()

	adapter := &YouTubeAdapter{
		BaseURL: srv.URL,
		APIKey:  "test-key",
		Client:  srv.Client(),
		Now:     func() time.Time { return fixedNow },
	}
	items, err := adapter.Collect(context.Background(), map[string]any{"video_ids": []string{"abc123"}})
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 comment item, got %d", len(items))
	}
	if items[0].ExpiresAt == nil || !items[0].ExpiresAt.Equal(fixedNow.Add(30*24*time.Hour)) {
		t.Fatalf("expected 30-day expiry, got %v", items[0].ExpiresAt)
	}
	if strings.Contains(items[0].Title, "Nguyen Van A") || strings.Contains(items[0].ExcerptSanitized, "Nguyen Van A") {
		t.Fatal("expected author PII stripped")
	}
}

func TestRedditCommercialLicenseGuard(t *testing.T) {
	if err := ValidateSourceEnablement(true, false, true); err == nil {
		t.Fatal("expected error when enabling commercial-license-gated source without confirmation")
	}
	if err := ValidateSourceEnablement(true, true, true); err != nil {
		t.Fatalf("expected enablement allowed once commercial license confirmed, got %v", err)
	}
	if err := ValidateSourceEnablement(true, false, false); err != nil {
		t.Fatalf("expected disabling to be allowed, got %v", err)
	}
}

func TestCleanHTMLTextUnescapesEntities(t *testing.T) {
	in := `Using &quot;send as&quot; &amp; haven&#39;t fixed &amp;quot;-all&amp;quot;`
	want := `Using "send as" & haven't fixed "-all"`
	if got := cleanHTMLText(in); got != want {
		t.Fatalf("cleanHTMLText(%q) = %q, want %q", in, got, want)
	}
}
