package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type CollectedItem struct {
	ExternalID       string         `json:"external_id"`
	SourceURL        string         `json:"source_url"`
	Title            string         `json:"title"`
	ExcerptSanitized string         `json:"excerpt_sanitized"`
	Language         string         `json:"language"`
	Engagement       map[string]any `json:"engagement"`
	LicenseTag       string         `json:"license_tag"`
	ExpiresAt        *time.Time     `json:"expires_at,omitempty"`
}

type Adapter interface {
	Platform() string
	Collect(ctx context.Context, cfg map[string]any) ([]CollectedItem, error)
}

func StableExternalID(prefix, raw string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(raw))))
	return prefix + "_" + hex.EncodeToString(sum[:8])
}

// StackExchangeAdapter fetches question metadata (title/link/metrics only; never copies answer bodies)
// via the official Stack Exchange API v2.3.
type StackExchangeAdapter struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func (a *StackExchangeAdapter) Platform() string { return "stackexchange" }

func (a *StackExchangeAdapter) Collect(ctx context.Context, cfg map[string]any) ([]CollectedItem, error) {
	base := a.BaseURL
	if base == "" {
		base = "https://api.stackexchange.com/2.3"
	}
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	sites := stringSlice(cfg["sites"])
	if len(sites) == 0 {
		sites = []string{"superuser"}
	}
	tags := stringSlice(cfg["tags"])
	dayIdx := time.Now().UTC().YearDay()

	// Rotate through up to 2 tags per run and paginate by day so daily collection
	// continuously discovers fresh technical Q&As instead of repeating page 1 of tags[0].
	selectedTags := []string{""}
	if len(tags) > 0 {
		selectedTags = selectedTags[:0]
		limit := len(tags)
		if limit > 2 {
			limit = 2
		}
		for i := 0; i < limit; i++ {
			selectedTags = append(selectedTags, tags[(dayIdx+i)%len(tags)])
		}
	}
	pageNum := (dayIdx % 4) + 1
	sortBy := "votes"
	if dayIdx%2 == 1 {
		sortBy = "activity"
	}

	seenQ := map[string]bool{}
	var out []CollectedItem
	for _, seSite := range sites {
		for _, tagged := range selectedTags {
			u, err := url.Parse(strings.TrimRight(base, "/") + "/questions")
			if err != nil {
				return nil, err
			}
			q := u.Query()
			q.Set("order", "desc")
			q.Set("sort", sortBy)
			q.Set("site", seSite)
			q.Set("pagesize", "10")
			q.Set("page", fmt.Sprintf("%d", pageNum))
			if tagged != "" {
				q.Set("tagged", tagged)
			}
			if a.APIKey != "" {
				q.Set("key", a.APIKey)
			}
			u.RawQuery = q.Encode()

			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
			if err != nil {
				return nil, err
			}
			resp, err := client.Do(req)
			if err != nil {
				return nil, fmt.Errorf("stackexchange fetch (%s): %w", seSite, err)
			}
			var payload struct {
				Items []struct {
					QuestionID int64    `json:"question_id"`
					Title      string   `json:"title"`
					Link       string   `json:"link"`
					Score      int      `json:"score"`
					ViewCount  int      `json:"view_count"`
					Tags       []string `json:"tags"`
				} `json:"items"`
			}
			decErr := json.NewDecoder(resp.Body).Decode(&payload)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("stackexchange status %d", resp.StatusCode)
			}
			if decErr != nil {
				return nil, fmt.Errorf("decode stackexchange: %w", decErr)
			}
			for _, item := range payload.Items {
				extID := fmt.Sprintf("se_%s_%d", seSite, item.QuestionID)
				if seenQ[extID] {
					continue
				}
				seenQ[extID] = true
				out = append(out, CollectedItem{
					ExternalID: extID,
					SourceURL:  item.Link,
					Title:      cleanHTMLText(item.Title),
					Language:   "en",
					Engagement: map[string]any{
						"score":      item.Score,
						"view_count": item.ViewCount,
						"tags":       item.Tags,
					},
					LicenseTag: "CC BY-SA 4.0 (topic signal only)",
				})
			}
		}
	}
	return out, nil
}

// GitHubAdapter fetches open/popular issue titles from configured repos via official GitHub REST API,
// stripping author usernames/PII.
type GitHubAdapter struct {
	BaseURL string
	Token   string
	Client  *http.Client
}

func (a *GitHubAdapter) Platform() string { return "github" }

func (a *GitHubAdapter) Collect(ctx context.Context, cfg map[string]any) ([]CollectedItem, error) {
	base := a.BaseURL
	if base == "" {
		base = "https://api.github.com"
	}
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	repos := stringSlice(cfg["repos"])
	ghPage := (time.Now().UTC().YearDay() % 3) + 1
	noiseTitles := []string{
		"license", "licensing", "gpl", "mit ", "open source", "gaslighting",
		"contributor agreement", "code of conduct", "roadmap", "rfc:", "proposal:",
		"choosing the javascript framework",
	}
	var out []CollectedItem
	for _, repo := range repos {
		repo = strings.TrimSpace(repo)
		if !strings.Contains(repo, "/") {
			continue
		}
		endpoint := fmt.Sprintf("%s/repos/%s/issues?state=all&sort=updated&direction=desc&per_page=15&page=%d",
			strings.TrimRight(base, "/"), repo, ghPage)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "QueryForge-Editorial-Engine")
		if a.Token != "" {
			req.Header.Set("Authorization", "Bearer "+a.Token)
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("github fetch (%s): %w", repo, err)
		}
		var issues []struct {
			ID          int64  `json:"id"`
			HTMLURL     string `json:"html_url"`
			Title       string `json:"title"`
			Comments    int    `json:"comments"`
			PullRequest any    `json:"pull_request"`
			Reactions   struct {
				TotalCount int `json:"total_count"`
			} `json:"reactions"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&issues)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("github status %d for %s", resp.StatusCode, repo)
		}
		if decErr != nil {
			return nil, fmt.Errorf("decode github: %w", decErr)
		}
		for _, issue := range issues {
			if issue.PullRequest != nil {
				continue
			}
			lowerTitle := strings.ToLower(issue.Title)
			skipNoise := false
			for _, kw := range noiseTitles {
				if strings.Contains(lowerTitle, kw) {
					skipNoise = true
					break
				}
			}
			if skipNoise {
				continue
			}
			out = append(out, CollectedItem{
				ExternalID: fmt.Sprintf("gh_%d", issue.ID),
				SourceURL:  issue.HTMLURL,
				Title:      cleanHTMLText(issue.Title),
				Language:   "en",
				Engagement: map[string]any{
					"comments":  issue.Comments,
					"reactions": issue.Reactions.TotalCount,
					"repo":      repo,
				},
				LicenseTag: "GitHub API (topic signal only; PII stripped)",
			})
		}
	}
	return out, nil
}

// YouTubeAdapter fetches top comments from curated video IDs via YouTube Data API v3,
// strips author PII, and enforces a 30-day retention expiration per YouTube API ToS.
type YouTubeAdapter struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
	Now     func() time.Time
}

func (a *YouTubeAdapter) Platform() string { return "youtube" }

func (a *YouTubeAdapter) Collect(ctx context.Context, cfg map[string]any) ([]CollectedItem, error) {
	if a.APIKey == "" {
		return nil, errors.New("YOUTUBE_API_KEY is required for YouTube collection")
	}
	base := a.BaseURL
	if base == "" {
		base = "https://www.googleapis.com/youtube/v3"
	}
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	nowFn := a.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	videoIDs := stringSlice(cfg["video_ids"])
	var out []CollectedItem
	for _, vid := range videoIDs {
		u, err := url.Parse(strings.TrimRight(base, "/") + "/commentThreads")
		if err != nil {
			return nil, err
		}
		q := u.Query()
		q.Set("part", "snippet")
		q.Set("videoId", vid)
		q.Set("order", "relevance")
		q.Set("maxResults", "20")
		q.Set("textFormat", "plainText")
		q.Set("key", a.APIKey)
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("youtube fetch (%s): %w", vid, err)
		}
		var payload struct {
			Items []struct {
				ID      string `json:"id"`
				Snippet struct {
					TopLevelComment struct {
						Snippet struct {
							TextDisplay string `json:"textDisplay"`
							LikeCount   int    `json:"likeCount"`
						} `json:"snippet"`
					} `json:"topLevelComment"`
				} `json:"snippet"`
			} `json:"items"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&payload)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("youtube status %d", resp.StatusCode)
		}
		if decErr != nil {
			return nil, fmt.Errorf("decode youtube: %w", decErr)
		}

		exp := nowFn().UTC().Add(30 * 24 * time.Hour)
		for _, item := range payload.Items {
			text := cleanHTMLText(item.Snippet.TopLevelComment.Snippet.TextDisplay)
			if !strings.Contains(text, "?") && len([]rune(text)) < 20 {
				continue
			}
			title := truncateRunes(text, 160)
			out = append(out, CollectedItem{
				ExternalID:       "yt_" + item.ID,
				SourceURL:        "https://www.youtube.com/watch?v=" + vid,
				Title:            title,
				ExcerptSanitized: truncateRunes(text, 240),
				Language:         "vi",
				Engagement: map[string]any{
					"likes":    item.Snippet.TopLevelComment.Snippet.LikeCount,
					"video_id": vid,
				},
				LicenseTag: "YouTube API v3 (PII stripped, 30-day expiry)",
				ExpiresAt:  &exp,
			})
		}
	}
	return out, nil
}

// DataForSEOVNAdapter collects seed-expanded Vietnamese question candidates.
// When credentials are absent, returns clearly labeled demo seed items rather than unauthorized scraping.
type DataForSEOVNAdapter struct {
	Login    string
	Password string
	BaseURL  string
	Client   *http.Client
}

func (a *DataForSEOVNAdapter) Platform() string { return "dataforseo_vn" }

func (a *DataForSEOVNAdapter) Collect(ctx context.Context, cfg map[string]any) ([]CollectedItem, error) {
	seeds := stringSlice(cfg["seeds"])
	if len(seeds) == 0 {
		seeds = []string{"cấu hình spf dkim dmarc", "lỗi wordpress database connection"}
	}

	// If no paid DataForSEO credentials configured, produce clearly labeled demo seed items.
	if strings.TrimSpace(a.Login) == "" || strings.TrimSpace(a.Password) == "" {
		out := make([]CollectedItem, 0, len(seeds))
		for _, seed := range seeds {
			q := strings.TrimSpace(seed)
			if q == "" {
				continue
			}
			out = append(out, CollectedItem{
				ExternalID: StableExternalID("dfs_demo", q),
				SourceURL:  "",
				Title:      q,
				Language:   "vi",
				Engagement: map[string]any{"provider": "demo_mock", "seed": q},
				LicenseTag: "DataForSEO VN (demo seed — set DATAFORSEO_LOGIN/PASSWORD for live API)",
			})
		}
		return out, nil
	}

	base := a.BaseURL
	if base == "" {
		base = "https://api.dataforseo.com/v3"
	}
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	var out []CollectedItem
	for _, seed := range seeds {
		bodyBytes, _ := json.Marshal([]map[string]any{
			{
				"keyword":       seed,
				"location_code": 2704,
				"language_code": "vi",
			},
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/serp/google/autocomplete/live/advanced", strings.NewReader(string(bodyBytes)))
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth(a.Login, a.Password)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("dataforseo autocomplete: %w", err)
		}
		var payload struct {
			Tasks []struct {
				Result []struct {
					Items []struct {
						Suggestion string `json:"suggestion"`
					} `json:"items"`
				} `json:"result"`
			} `json:"tasks"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&payload)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("dataforseo autocomplete status %d", resp.StatusCode)
		}
		if decErr != nil {
			return nil, decErr
		}
		for _, task := range payload.Tasks {
			for _, res := range task.Result {
				for _, item := range res.Items {
					s := cleanHTMLText(item.Suggestion)
					if s == "" {
						continue
					}
					out = append(out, CollectedItem{
						ExternalID: StableExternalID("dfs_ac", s),
						Title:      s,
						Language:   "vi",
						Engagement: map[string]any{"provider": "dataforseo", "seed": seed},
						LicenseTag: "DataForSEO VN API",
					})
				}
			}
		}
	}
	return out, nil
}

func ValidateSourceEnablement(requiresCommercialLicense, commercialLicenseConfirmed, wantsEnabled bool) error {
	if wantsEnabled && requiresCommercialLicense && !commercialLicenseConfirmed {
		return errors.New("commercial license confirmation is required before enabling this automated source")
	}
	return nil
}

func stringSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, elem := range t {
			if s, ok := elem.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	default:
		return nil
	}
}

func cleanHTMLText(s string) string {
	// Unescape twice to handle occasionally double-encoded API payloads (e.g. &amp;quot;).
	out := html.UnescapeString(html.UnescapeString(s))
	out = strings.ReplaceAll(out, "\u00a0", " ")
	return strings.TrimSpace(out)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
