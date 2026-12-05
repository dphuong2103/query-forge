package automation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/ai"
)

var (
	dateNoiseRe = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b|\b\d{1,2}/\d{1,2}/\d{4}\b|\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]* \d{1,2},? \d{4}\b`)
	wsNormRe    = regexp.MustCompile(`\s+`)
)

// HashNormalizedSourceContent normalizes volatile date/whitespace noise before
// SHA-256 hashing so minor timestamp refreshes don't false-trigger article updates.
func HashNormalizedSourceContent(rawText string) (hash string, normLen int) {
	s := strings.ToLower(strings.TrimSpace(rawText))
	s = dateNoiseRe.ReplaceAllString(s, " ")
	s = wsNormRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:]), len(s)
}

// IsMeaningfulSourceChange returns true if the content hash changed AND the
// document actually changed meaningfully (not a tiny 1-2 word footer tweak).
func IsMeaningfulSourceChange(prevHash string, prevLen int, nextHash string, nextLen int) bool {
	if prevHash == "" || prevHash == nextHash {
		return false
	}
	delta := int(math.Abs(float64(nextLen - prevLen)))
	// If length changed by >= 40 chars or >= 1% of document length, OR if hash changed on a concise doc.
	if delta >= 40 || (prevLen > 0 && float64(delta)/float64(prevLen) >= 0.01) {
		return true
	}
	// Even with identical length, a hash change on a real doc (e.g. a number/limit changed from 10 to 15) is meaningful.
	return nextLen >= 100
}

type RefreshResult struct {
	URLsChecked        int      `json:"urls_checked"`
	URLsSucceeded      int      `json:"urls_succeeded"`
	URLsFailed         int      `json:"urls_failed"`
	FetchFailRatePct   float64  `json:"fetch_fail_rate_pct"`
	ChangedURLs        []string `json:"changed_urls"`
	FlaggedArticleIDs  []string `json:"flagged_article_ids"`
}

// RunRefreshCore re-fetches all cited source pages across published articles,
// updates source_snapshots content hashes, and flags articles whose sources
// changed meaningfully with needs_refresh=TRUE.
func (s *Service) RunRefreshCore(ctx context.Context, dryRun bool, logf func(string, ...any)) (RefreshResult, error) {
	res := RefreshResult{
		ChangedURLs:       []string{},
		FlaggedArticleIDs: []string{},
	}
	if s.pool == nil {
		return res, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, title, references_json
		FROM articles
		WHERE status = 'published' AND rejected_mode = ''
	`)
	if err != nil {
		return res, err
	}
	defer rows.Close()

	urlToArticles := map[string][]uuid.UUID{}
	var allURLs []string
	for rows.Next() {
		var aid uuid.UUID
		var title string
		var refsRaw []byte
		if rows.Scan(&aid, &title, &refsRaw) != nil {
			continue
		}
		var refs []ai.ReferenceItem
		_ = json.Unmarshal(refsRaw, &refs)
		for _, r := range refs {
			u := strings.TrimSpace(r.URL)
			if u == "" {
				continue
			}
			if _, exists := urlToArticles[u]; !exists {
				allURLs = append(allURLs, u)
			}
			urlToArticles[u] = append(urlToArticles[u], aid)
		}
	}

	res.URLsChecked = len(allURLs)
	logf("▶ Kiểm tra cập nhật (Weekly Refresh) cho %d URL nguồn trích dẫn...\n", len(allURLs))
	if len(allURLs) == 0 {
		return res, nil
	}

	flaggedSet := map[uuid.UUID]bool{}
	for _, u := range allURLs {
		var fetched ai.FetchedSource
		var fErr error
		// Retry failed fetches up to 2 times.
		for attempt := 0; attempt <= 2; attempt++ {
			fctx, cancel := context.WithTimeout(ctx, 18*time.Second)
			fetched, fErr = s.fetcher.FetchFull(fctx, u)
			cancel()
			if fErr == nil && fetched.StatusCode >= 200 && fetched.StatusCode < 400 {
				break
			}
		}

		if fErr != nil || fetched.StatusCode < 200 || fetched.StatusCode >= 400 {
			res.URLsFailed++
			errMsg := ""
			if fErr != nil {
				errMsg = fErr.Error()
			} else {
				errMsg = fmt.Sprintf("HTTP %d", fetched.StatusCode)
			}
			logf("  ✖ Lỗi tải %s: %s\n", u, errMsg)
			if !dryRun {
				_, _ = s.pool.Exec(ctx, `
					INSERT INTO source_snapshots (url, last_status_code, last_checked_at, last_error)
					VALUES ($1, $2, NOW(), $3)
					ON CONFLICT (url) DO UPDATE SET
						last_status_code = EXCLUDED.last_status_code,
						last_checked_at = NOW(),
						last_error = EXCLUDED.last_error
				`, u, fetched.StatusCode, errMsg)
			}
			continue
		}

		res.URLsSucceeded++
		nextHash, nextLen := HashNormalizedSourceContent(fetched.ExtractedText)

		var prevHash string
		var prevLen int
		_ = s.pool.QueryRow(ctx, `SELECT content_hash, normalized_length FROM source_snapshots WHERE url = $1`, u).Scan(&prevHash, &prevLen)

		changed := IsMeaningfulSourceChange(prevHash, prevLen, nextHash, nextLen)
		if changed {
			res.ChangedURLs = append(res.ChangedURLs, u)
			logf("  ⚠ Nguồn thay đổi nội dung: %s (độ dài %d → %d)\n", u, prevLen, nextLen)
		}

		if !dryRun {
			if changed {
				_, _ = s.pool.Exec(ctx, `
					INSERT INTO source_snapshots (url, content_hash, normalized_length, last_status_code, last_checked_at, last_changed_at, last_error)
					VALUES ($1, $2, $3, $4, NOW(), NOW(), '')
					ON CONFLICT (url) DO UPDATE SET
						content_hash = EXCLUDED.content_hash,
						normalized_length = EXCLUDED.normalized_length,
						last_status_code = EXCLUDED.last_status_code,
						last_checked_at = NOW(),
						last_changed_at = NOW(),
						last_error = ''
				`, u, nextHash, nextLen, fetched.StatusCode)
				reason := fmt.Sprintf("Tài liệu nguồn %s đã thay đổi nội dung (phát hiện ngày %s).", u, time.Now().In(VietnamLocation("Asia/Ho_Chi_Minh")).Format("02/01/2006"))
				for _, aid := range urlToArticles[u] {
					_, _ = s.pool.Exec(ctx, `UPDATE articles SET needs_refresh = TRUE, refresh_reason = $2, updated_at = NOW() WHERE id = $1`, aid, reason)
					if !flaggedSet[aid] {
						flaggedSet[aid] = true
						res.FlaggedArticleIDs = append(res.FlaggedArticleIDs, aid.String())
					}
				}
			} else {
				_, _ = s.pool.Exec(ctx, `
					INSERT INTO source_snapshots (url, content_hash, normalized_length, last_status_code, last_checked_at, last_error)
					VALUES ($1, $2, $3, $4, NOW(), '')
					ON CONFLICT (url) DO UPDATE SET
						content_hash = EXCLUDED.content_hash,
						normalized_length = EXCLUDED.normalized_length,
						last_status_code = EXCLUDED.last_status_code,
						last_checked_at = NOW(),
						last_error = ''
				`, u, nextHash, nextLen, fetched.StatusCode)
			}
		} else if changed {
			for _, aid := range urlToArticles[u] {
				if !flaggedSet[aid] {
					flaggedSet[aid] = true
					res.FlaggedArticleIDs = append(res.FlaggedArticleIDs, aid.String())
				}
			}
		}
	}

	if res.URLsChecked > 0 {
		res.FetchFailRatePct = math.Round((float64(res.URLsFailed)/float64(res.URLsChecked))*1000) / 10
	}
	logf("✓ Refresh xong: %d/%d URL thành công, %d nguồn đổi nội dung, %d bài gắn cờ «cần cập nhật».\n",
		res.URLsSucceeded, res.URLsChecked, len(res.ChangedURLs), len(res.FlaggedArticleIDs))
	return res, nil
}
