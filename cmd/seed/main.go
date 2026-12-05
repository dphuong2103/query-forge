package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/site"
)

type pilotClusterSeed struct {
	Slug        string
	Name        string
	Description string
	Incumbents  []string
}

var pilotClusters = []pilotClusterSeed{
	{
		Slug:        "email-workspace",
		Name:        "Email & Workspace",
		Description: "Thiết lập email tên miền riêng với Google Workspace, Microsoft 365 và cấu hình SPF/DKIM/DMARC.",
		Incumbents:  []string{"tenten.vn", "matbao.net", "pavietnam.vn", "inet.vn"},
	},
	{
		Slug:        "ban-hang-quoc-te",
		Name:        "Bán hàng quốc tế",
		Description: "Hướng dẫn thiết lập và vận hành tài khoản bán hàng quốc tế với Etsy, Shopify và Payoneer.",
		Incumbents:  []string{"sapo.vn", "haravan.com", "kiotviet.vn", "fptshop.com.vn"},
	},
	{
		Slug:        "tu-dong-hoa",
		Name:        "Tự động hoá",
		Description: "Google Sheets, Apps Script, Excel, Notion, Make/n8n cho công việc kinh doanh và vận hành.",
		Incumbents:  []string{"quantrimang.com", "thegioididong.com", "fptshop.com.vn", "gitiho.com"},
	},
	{
		Slug:        "wordpress-hosting",
		Name:        "WordPress & Hosting",
		Description: "Quản trị WordPress và Nginx/MariaDB, cấu hình DNS trên Cloudflare, sao lưu và cải thiện tốc độ website.",
		Incumbents:  []string{"azdigi.com", "vietnix.vn", "matbao.net", "tinohost.com"},
	},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("seed completed successfully")
}

func run() error {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx := context.Background()
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	q := sqlc.New(pool)

	s, err := q.UpsertSite(ctx, sqlc.UpsertSiteParams{
		Slug:                site.DefaultSiteSlug,
		Name:                "Hỏi Đúng Chỗ",
		Domain:              "hoidungcho.com",
		Language:            "vi",
		CountryCode:         "VN",
		UmbrellaDescription: "Công cụ số và hướng dẫn vận hành thực tế",
		IsActive:            true,
	})
	if err != nil {
		return fmt.Errorf("upsert default site: %w", err)
	}

	_, err = q.EnsureSiteSettings(ctx, sqlc.EnsureSiteSettingsParams{
		SiteID:                  s.ID,
		AutoPublish:             false,
		DailyPublishCap:         5,
		TargetDailyCadenceMin:   1.0,
		TargetDailyCadenceMax:   1.5,
		HubMinPublishedArticles: 5,
		DailyAiBudgetUsd:        5.0,
		DailySerpBudgetUsd:      2.0,
		PerJobAiBudgetUsd:       1.0,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("ensure site settings: %w", err)
	}

	for _, c := range pilotClusters {
		_, err := q.EnsureCluster(ctx, sqlc.EnsureClusterParams{
			SiteID:               s.ID,
			Slug:                 c.Slug,
			Name:                 c.Name,
			Description:          c.Description,
			Status:               "active",
			IncumbentDomains:     site.NormalizeDomains(c.Incumbents),
			MinPublishedArticles: 5,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("ensure cluster %s: %w", c.Slug, err)
		}
	}

	defaultSources := []sqlc.EnsureSourceParams{
		{
			SiteID:                     s.ID,
			Platform:                   "manual",
			Name:                       "Nhập thủ công (Admin)",
			IsEnabled:                  true,
			RequiresCommercialLicense:  false,
			CommercialLicenseConfirmed: true,
			LicenseNote:                "Chỉ lưu ý tưởng câu hỏi/URL tham chiếu, không sao chép nội dung bên thứ ba.",
			ConfigJson:                 []byte(`{}`),
			RateLimitRpm:               60,
		},
		{
			SiteID:                     s.ID,
			Platform:                   "dataforseo_vn",
			Name:                       "DataForSEO VN (Autocomplete / PAA / SERP)",
			IsEnabled:                  true,
			RequiresCommercialLicense:  false,
			CommercialLicenseConfirmed: true,
			LicenseNote:                "Nhà cung cấp SERP thương mại hợp lệ (location_code=2704, hl=vi).",
			ConfigJson:                 []byte(`{"location_code":2704,"language_code":"vi","seeds":["cấu hình spf dkim dmarc","lỗi wordpress database","google apps script gửi email","tài khoản etsy bị khóa"]}`),
			RateLimitRpm:               30,
		},
		{
			SiteID:                     s.ID,
			Platform:                   "stackexchange",
			Name:                       "Stack Exchange API v2.3",
			IsEnabled:                  true,
			RequiresCommercialLicense:  false,
			CommercialLicenseConfirmed: true,
			LicenseNote:                "CC BY-SA 4.0 — chỉ dùng tiêu đề/tín hiệu làm ý tưởng chủ đề, không sao chép hay dịch bài Q&A; kể từ 2024 data dump không còn trên Internet Archive.",
			ConfigJson:                 []byte(`{"sites":["superuser","webapps","wordpress"],"tags":["spf","dkim","google-apps-script","wordpress"]}`),
			RateLimitRpm:               30,
		},
		{
			SiteID:                     s.ID,
			Platform:                   "github",
			Name:                       "GitHub Issues & Discussions API",
			IsEnabled:                  true,
			RequiresCommercialLicense:  false,
			CommercialLicenseConfirmed: true,
			LicenseNote:                "GitHub REST API chính thức; loại bỏ tên người dùng/PII.",
			ConfigJson:                 []byte(`{"repos":["n8n-io/n8n","WordPress/gutenberg"]}`),
			RateLimitRpm:               30,
		},
		{
			SiteID:                     s.ID,
			Platform:                   "youtube",
			Name:                       "YouTube Data API v3 (Bình luận)",
			IsEnabled:                  false,
			RequiresCommercialLicense:  false,
			CommercialLicenseConfirmed: true,
			LicenseNote:                "Bắt buộc xóa/làm mới dữ liệu bình luận thô trong vòng 30 ngày và loại bỏ PII tác giả.",
			ConfigJson:                 []byte(`{"video_ids":[]}`),
			RateLimitRpm:               20,
		},
		{
			SiteID:                     s.ID,
			Platform:                   "comment",
			Name:                       "Bình luận độc giả (Hỏi thêm)",
			IsEnabled:                  true,
			RequiresCommercialLicense:  false,
			CommercialLicenseConfirmed: true,
			LicenseNote:                "Câu hỏi tiếp theo do độc giả gửi trực tiếp trong mục Thảo luận trên Hỏi Đúng Chỗ.",
			ConfigJson:                 []byte(`{}`),
			RateLimitRpm:               60,
		},
		{
			SiteID:                     s.ID,
			Platform:                   "reddit",
			Name:                       "Reddit OAuth2 API (Tạm khóa)",
			IsEnabled:                  false,
			RequiresCommercialLicense:  true,
			CommercialLicenseConfirmed: false,
			LicenseNote:                "TẠM KHÓA: Yêu cầu giấy phép thương mại của Reddit trước khi thu thập tự động cho website có doanh thu.",
			ConfigJson:                 []byte(`{"subreddits":["techsupport","wordpress","GoogleAppsScript","EtsySellers"]}`),
			RateLimitRpm:               15,
		},
	}

	for _, src := range defaultSources {
		_, err := q.EnsureSource(ctx, src)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("ensure source %s: %w", src.Platform, err)
		}
	}

	defaultPrompts := []sqlc.EnsurePromptVersionParams{
		{
			SiteID:        s.ID,
			Stage:         "research",
			Version:       1,
			ModelProvider: "mock",
			ModelName:     "mock-grounded-v1",
			SystemPrompt:  "Tổng hợp báo cáo nghiên cứu kỹ thuật tiếng Việt chỉ dựa trên tài liệu chính thức đã tải về; mọi luận điểm phải ánh xạ tới URL nguồn hợp lệ, không bịa nguồn và không nhận đã thử nghiệm vật lý.",
			IsActive:      true,
		},
		{
			SiteID:        s.ID,
			Stage:         "draft",
			Version:       1,
			ModelProvider: "mock",
			ModelName:     "mock-grounded-v1",
			SystemPrompt:  "Viết bài hướng dẫn tiếng Việt tự nhiên, ngắn gọn, có Trả lời nhanh trong 150 từ đầu, Phạm vi & Giới hạn rõ ràng, từng bước xử lý, và Nguồn tham khảo chỉ lấy từ báo cáo nghiên cứu.",
			IsActive:      true,
		},
		{
			SiteID:        s.ID,
			Stage:         "qa",
			Version:       1,
			ModelProvider: "mock",
			ModelName:     "mock-grounded-v1",
			SystemPrompt:  "Kiểm tra tính xác thực, đối chiếu URL nguồn, phát hiện nội dung bịa đặt thử nghiệm thực tế, kiểm tra độ tự nhiên của tiếng Việt và yêu cầu chỉnh sửa cụ thể.",
			IsActive:      true,
		},
	}
	for _, p := range defaultPrompts {
		_, err := q.EnsurePromptVersion(ctx, p)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("ensure prompt %s v%d: %w", p.Stage, p.Version, err)
		}
	}

	adminEmail := strings.ToLower(strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL")))
	adminPassword := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"))
	adminName := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_NAME"))
	if adminName == "" {
		adminName = "Ban biên tập Hỏi Đúng Chỗ"
	}

	if adminEmail != "" && adminPassword != "" {
		hash, err := auth.HashPassword(adminPassword)
		if err != nil {
			return fmt.Errorf("hash bootstrap admin password: %w", err)
		}
		if _, err := q.UpsertAdminUser(ctx, sqlc.UpsertAdminUserParams{
			Email:        adminEmail,
			DisplayName:  adminName,
			Role:         "admin",
			PasswordHash: hash,
			IsActive:     true,
		}); err != nil {
			return fmt.Errorf("upsert bootstrap admin: %w", err)
		}
	}

	return nil
}
