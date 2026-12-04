package scoring

import "testing"

func TestYMYLAutoRejectBeforeSERP(t *testing.T) {
	gate := CheckYMYLSafe(
		"How to declare Stripe income tax in Vietnam?",
		"Cách khai báo thuế thu nhập cá nhân khi nhận tiền từ Stripe về VN",
	)
	if gate.Passed {
		t.Fatal("expected tax/YMYL question to be auto-blocked")
	}
	eval := EvaluateTopic(EvaluateInput{
		OriginalQuestion: "How to declare Stripe income tax in Vietnam?",
		CanonicalQueryVI: "Cách khai báo thuế thu nhập cá nhân khi nhận tiền từ Stripe về VN",
		ClusterSlug:      "ban-hang-quoc-te",
	})
	if eval.GatesPassed || eval.TotalScore != 0 || eval.RoutingBucket != "auto_reject" {
		t.Fatalf("expected zero-score YMYL auto_reject, got %+v", eval)
	}
}

func TestMissingVolumeCapsDemandAndConfidence(t *testing.T) {
	eval := EvaluateTopic(EvaluateInput{
		OriginalQuestion:        "WordPress error establishing database connection nginx",
		CanonicalQueryVI:        "Sửa lỗi Error establishing a database connection trên WordPress Nginx",
		ClusterSlug:             "wordpress-hosting",
		ClusterIncumbents:       []string{"azdigi.com", "vietnix.vn", "matbao.net"},
		SourceEngagementScore:   25,
		OfficialSourceReachable: true,
		SERP: SERPResponse{
			CanonicalQuery: "Sửa lỗi Error establishing a database connection trên WordPress Nginx",
			MonthlyVolume:  nil, // missing VN volume
			InAutocomplete: true,
			InPAA:          true,
			Provider:       "dataforseo",
			Results: []SERPResult{
				{Rank: 1, URL: "https://developer.wordpress.org/advanced-administration/", Domain: "developer.wordpress.org", Language: "en"},
				{Rank: 2, URL: "https://superuser.com/questions/123", Domain: "superuser.com", Language: "en"},
				{Rank: 3, URL: "https://azdigi.com/blog/fix-db", Domain: "azdigi.com", Language: "vi"},
				{Rank: 4, URL: "https://vietnix.vn/fix-db", Domain: "vietnix.vn", Language: "vi"},
			},
		},
	})
	if !eval.GatesPassed {
		t.Fatalf("expected gates passed, got %+v", eval.Gates)
	}
	if eval.Confidence != "medium" {
		t.Fatalf("expected confidence capped at medium on volume_missing, got %s", eval.Confidence)
	}
	foundDemand := false
	for _, f := range eval.Breakdown {
		if f.Key == "search_demand" {
			foundDemand = true
			if f.Score > 12 || f.MissingFlag != "volume_missing" {
				t.Fatalf("expected search_demand capped <= 12 with volume_missing, got %+v", f)
			}
		}
		if f.Key == "vn_serp_gap" && f.Score < 20 {
			t.Fatalf("expected cluster incumbent domains (azdigi/vietnix) + EN results to award high SERP gap, got %+v", f)
		}
	}
	if !foundDemand {
		t.Fatal("search_demand factor missing")
	}
}

func TestDuplicateSERPOverlapFailsNonDuplicateGate(t *testing.T) {
	urls := []string{
		"https://support.google.com/a/answer/33786",
		"https://superuser.com/questions/1",
		"https://matbao.net/spf",
		"https://tinhte.vn/spf",
		"https://azdigi.com/spf",
	}
	eval := EvaluateTopic(EvaluateInput{
		OriginalQuestion:        "SPF DKIM DMARC Gmail spam",
		CanonicalQueryVI:        "Cấu hình SPF DKIM DMARC cho tên miền riêng không bị vào spam",
		ClusterSlug:             "email-workspace",
		OfficialSourceReachable: true,
		SERP: SERPResponse{
			Provider: "dataforseo",
			Results: []SERPResult{
				{Rank: 1, URL: urls[0], Domain: "support.google.com", Language: "en"},
				{Rank: 2, URL: urls[1], Domain: "superuser.com", Language: "en"},
				{Rank: 3, URL: urls[2], Domain: "matbao.net", Language: "vi"},
				{Rank: 4, URL: urls[3], Domain: "tinhte.vn", Language: "vi"},
				{Rank: 5, URL: urls[4], Domain: "azdigi.com", Language: "vi"},
			},
		},
		ExistingTopics: []ExistingTopicSERP{
			{
				TopicID:            "existing-topic-1",
				NormalizedQueryKey: "other query key",
				TopURLs:            urls[:3], // 3/5 = 60% overlap >= 40%
			},
		},
	})
	if eval.Gates.NonDuplicateIntent.Passed {
		t.Fatalf("expected NonDuplicateIntent gate to fail at %.2f overlap", eval.SERPOverlapRatio)
	}
	if eval.DuplicateTopicID != "existing-topic-1" {
		t.Fatalf("expected duplicate topic id existing-topic-1, got %q", eval.DuplicateTopicID)
	}
}
