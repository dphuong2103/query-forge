package site

import (
	"reflect"
	"testing"

	"github.com/orca/query-forge/internal/db/sqlc"
)

func TestNormalizeDomains(t *testing.T) {
	got := NormalizeDomains([]string{
		"https://www.AZDIGI.com/blog/test",
		"Vietnix.VN ",
		"matbao.net:443/hosting",
		"azdigi.com",
		"invalid",
		"",
	})
	want := []string{"azdigi.com", "matbao.net", "vietnix.vn"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizeDomains() = %v, want %v", got, want)
	}
}

func TestValidateSiteSettings(t *testing.T) {
	valid := sqlc.UpdateSiteSettingsParams{
		AutoPublish:             false,
		DailyPublishCap:         5,
		TargetDailyCadenceMin:   1.0,
		TargetDailyCadenceMax:   1.5,
		HubMinPublishedArticles: 5,
		DailyAiBudgetUsd:        5.0,
		DailySerpBudgetUsd:      2.0,
		PerJobAiBudgetUsd:       1.0,
	}
	if err := ValidateSiteSettings(valid); err != nil {
		t.Fatalf("expected valid settings, got error: %v", err)
	}

	badCap := valid
	badCap.DailyPublishCap = 0
	if err := ValidateSiteSettings(badCap); err == nil {
		t.Fatal("expected error for daily_publish_cap=0")
	}

	badBudget := valid
	badBudget.DailyAiBudgetUsd = -1
	if err := ValidateSiteSettings(badBudget); err == nil {
		t.Fatal("expected error for negative budget")
	}
}
