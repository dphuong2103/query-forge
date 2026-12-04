package analytics

import "testing"

func TestDay60ForbidsKillAndUsesLeadingIndicatorsOnly(t *testing.T) {
	// Terrible metrics at Day 60 MUST still return WATCH (never KILL).
	dec, _ := EvaluateCluster("day60", ClusterMetrics{
		EligibleArticles:        15,
		IndexationRatePct:       20,
		ArticlesWithImpressions: 5,
		WoWImpressionGrowthPct:  -10,
		PctTop20:                0,
		Clicks:                  0,
	})
	if dec != "WATCH" {
		t.Fatalf("expected WATCH (never KILL) at Day 60, got %s", dec)
	}

	// Strong leading indicators with 0% Top 20 MUST return SCALE at Day 60 (no ranking threshold!).
	dec, _ = EvaluateCluster("day60", ClusterMetrics{
		EligibleArticles:        15,
		IndexationRatePct:       86.7,
		ArticlesWithImpressions: 60.0,
		WoWImpressionGrowthPct:  18.5,
		PctTop20:                0, // proves Day 60 ignores ranking threshold
		AvgReviewMinutes:        15,
	})
	if dec != "SCALE" {
		t.Fatalf("expected SCALE on strong Day 60 leading indicators without Top-20 ranking, got %s", dec)
	}
}

func TestDay90AllowsScaleWatchAndKill(t *testing.T) {
	dec, _ := EvaluateCluster("day90", ClusterMetrics{
		EligibleArticles:      20,
		IndexationRatePct:     90,
		ArticlesWithClicksPct: 45,
		PctTop10:              25,
		AffiliateCTRPct:       3.2,
	})
	if dec != "SCALE" {
		t.Fatalf("expected SCALE at Day 90, got %s", dec)
	}

	dec, _ = EvaluateCluster("day90", ClusterMetrics{
		EligibleArticles:      20,
		IndexationRatePct:     55,
		ArticlesWithClicksPct: 5,
		Impressions:           400,
		CTRPct:                0.4,
	})
	if dec != "KILL" {
		t.Fatalf("expected KILL at Day 90 for weak cluster, got %s", dec)
	}

	dec, _ = EvaluateCluster("day90", ClusterMetrics{
		EligibleArticles:      20,
		IndexationRatePct:     80,
		ArticlesWithClicksPct: 20,
		Impressions:           1200,
		CTRPct:                1.5,
		PctTop10:              10,
		AffiliateCTRPct:       1.0,
	})
	if dec != "WATCH" {
		t.Fatalf("expected WATCH at Day 90 for mid-performing cluster, got %s", dec)
	}
}
