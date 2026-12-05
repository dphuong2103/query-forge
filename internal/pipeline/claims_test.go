package pipeline_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/pipeline"
)

func TestVerifyClaimMapExactNormalizedAndMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>RFC 7208</title></head><body>
			<p>SPF implementations MUST limit the total number of those terms to 10 during SPF evaluation, to avoid unreasonable load on the DNS.</p>
			<p>5.5. "ptr" (do not use) — This mechanism SHOULD NOT be published.</p>
		</body></html>`))
	}))
	defer srv.Close()

	fetcher := &ai.SafeFetcher{AllowLoopback: true}
	claims := []pipeline.ClaimEntry{
		{
			ID:        "c1",
			Claim:     "Tối đa 10 DNS lookup khi đánh giá SPF",
			SourceURL: srv.URL + "/rfc7208",
			Quote:     "SPF implementations MUST limit the total number of those terms to 10 during SPF evaluation",
			Category:  "limit",
		},
		{
			ID:        "c2",
			Claim:     "Cơ chế ptr không nên dùng",
			SourceURL: srv.URL + "/rfc7208",
			// Curly quotes + different casing/whitespace -> should still pass normalized match
			Quote:    "this mechanism SHOULD NOT be published.",
			Category: "guidance",
		},
		{
			ID:        "c3",
			Claim:     "Giới hạn 999 byte UDP",
			SourceURL: srv.URL + "/rfc7208",
			Quote:     "UDP packets must never exceed 999 bytes under any circumstances",
			Category:  "limit",
		},
	}

	verified, pages, flags := pipeline.VerifyClaimMap(context.Background(), fetcher, claims)
	if len(pages) != 1 {
		t.Fatalf("expected 1 deduplicated fetched page, got %d", len(pages))
	}
	if !verified[0].Verified || verified[0].MatchMethod != "exact" {
		t.Fatalf("c1 expected exact verified, got %+v", verified[0])
	}
	if !verified[1].Verified || verified[1].MatchMethod != "normalized" {
		t.Fatalf("c2 expected normalized verified, got %+v", verified[1])
	}
	if verified[2].Verified || verified[2].MatchMethod != "not_found" {
		t.Fatalf("c3 expected not_found, got %+v", verified[2])
	}
	if len(flags) != 1 || flags[0].Type != "unverified_claim" || flags[0].Severity != "blocking" {
		t.Fatalf("expected 1 blocking unverified_claim flag, got %+v", flags)
	}
}

func TestExtractNormativeSnippetsCapturesRFC7208PtrShouldNot(t *testing.T) {
	// Simulate a long RFC document where Section 5.5 ("ptr") is far past 20,000 chars.
	var doc strings.Builder
	doc.WriteString("RFC 7208 Sender Policy Framework (SPF) for Authorizing Use of Domains in Email.\n\n")
	for i := 0; i < 60; i++ {
		doc.WriteString("Section filler text describing routine syntax parsing and ABNF grammar rules for domain labels and macros in mail transfer agents.\n\n")
	}
	doc.WriteString("5.5. \"ptr\" (do not use)\n\nThis mechanism tests whether the DNS reverse-mapping for <ip> exists and correctly points to a domain name within a particular domain. This mechanism SHOULD NOT be published. See the note at the end of this section for more information.\n\n")
	for i := 0; i < 40; i++ {
		doc.WriteString("Additional appendix examples and historical notes about sender ID compatibility.\n\n")
	}

	articleDraft := "Mỗi lần đánh giá SPF chỉ được phép tối đa 10 thuật ngữ gây tra cứu DNS: include, a, mx, ptr, exists và modifier redirect."
	snippets := pipeline.ExtractNormativeSnippets(doc.String(), articleDraft, 3000)
	if !strings.Contains(snippets, "This mechanism SHOULD NOT be published") {
		t.Fatalf("expected normative extractor to preserve RFC 7208 ptr SHOULD NOT warning; got:\n%s", snippets)
	}
}

func TestSelectTopClaimsForReviewAndCompletion(t *testing.T) {
	claims := []pipeline.ClaimEntry{
		{ID: "1", Claim: "Giới thiệu chung", SourceURL: "https://a.example", Quote: "General overview quote text here", Verified: true, Importance: 3},
		{ID: "2", Claim: "Giới hạn 10 DNS lookup", SourceURL: "https://a.example", Quote: "limit to 10 DNS lookups", Verified: true, Category: "limit", Importance: 9},
		{ID: "3", Claim: "Giới hạn 255 ký tự mỗi chuỗi TXT", SourceURL: "https://b.example", Quote: "255 characters per character-string", Verified: true, Category: "limit", Importance: 8},
		{ID: "4", Claim: "UDP DNS giữ dưới 512 byte", SourceURL: "https://c.example", Quote: "messages carried by UDP are restricted to 512 bytes", Verified: true, Category: "number", Importance: 10},
	}
	top := pipeline.SelectTopClaimsForReview(claims, 3)
	if len(top) != 3 {
		t.Fatalf("expected 3 top claims, got %d", len(top))
	}
	if top[0].ID != "4" || top[1].ID != "2" || top[2].ID != "3" {
		t.Fatalf("unexpected top-3 ordering: %+v", top)
	}

	checks := []pipeline.HumanClaimCheck{
		{ClaimID: "4", Claim: top[0].Claim, SourceURL: top[0].SourceURL, Quote: top[0].Quote, Checked: true},
		{ClaimID: "2", Claim: top[1].Claim, SourceURL: top[1].SourceURL, Quote: top[1].Quote, Checked: true},
		{ClaimID: "3", Claim: top[2].Claim, SourceURL: top[2].SourceURL, Quote: top[2].Quote, Checked: false},
	}
	if pipeline.ClaimChecksComplete(checks, claims) {
		t.Fatal("expected incomplete when only 2 of 3 checked")
	}
	checks[2].Checked = true
	if !pipeline.ClaimChecksComplete(checks, claims) {
		t.Fatal("expected complete when all 3 checked")
	}
}
