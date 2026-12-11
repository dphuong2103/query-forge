package automation

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/orca/query-forge/internal/scoring"
)

type ExistingArticleRef struct {
	ID          uuid.UUID
	TopicID     uuid.UUID
	ClusterID   uuid.UUID
	Title       string
	Slug        string
	QueryKey    string
	SERPURLs    []string
	PublishedAt string
}

type TopicCandidate struct {
	ID                    uuid.UUID
	ClusterID             uuid.UUID
	ClusterSlug           string
	ClusterName           string
	CanonicalQueryVI      string
	OriginalQuestion      string
	Score                 int
	Status                string
	GatesPassed           bool
	Pinned                bool
	Skipped               bool
	Blocked               bool
	UpdateTargetArticleID *uuid.UUID
	SERPURLs              []string
}

type SelectedWorkItem struct {
	Kind            string     `json:"kind"` // "new_article" | "update_existing" | "stale_refresh"
	TopicID         *uuid.UUID `json:"topic_id,omitempty"`
	ArticleID       *uuid.UUID `json:"article_id,omitempty"`
	ClusterID       uuid.UUID  `json:"cluster_id"`
	ClusterSlug     string     `json:"cluster_slug"`
	Title           string     `json:"title"`
	Score           int        `json:"score"`
	SelectionReason string     `json:"selection_reason"`
	Similarity      float64    `json:"similarity,omitempty"`
}

// ComputeTopicArticleSimilarity computes similarity in [0, 1] between a topic
// candidate and an existing article using the maximum of:
//  1. Semantic lexical similarity (normalized token Jaccard + word-bigram Dice)
//  2. SERP URL overlap ratio
func ComputeTopicArticleSimilarity(topicQuery string, topicSERPURLs []string, articleTitle string, articleQuery string, articleSERPURLs []string) float64 {
	best := 0.0
	for _, refText := range []string{articleTitle, articleQuery} {
		if strings.TrimSpace(refText) == "" {
			continue
		}
		lex := lexicalSimilarity(topicQuery, refText)
		if lex > best {
			best = lex
		}
	}
	if len(topicSERPURLs) > 0 && len(articleSERPURLs) > 0 {
		ov := serpURLOverlap(topicSERPURLs, articleSERPURLs)
		if ov > best {
			best = ov
		}
	}
	return math.Round(best*1000) / 1000
}

func lexicalSimilarity(a, b string) float64 {
	na := scoring.NormalizeQueryKey(a)
	nb := scoring.NormalizeQueryKey(b)
	if na == "" || nb == "" {
		return 0
	}
	if na == nb {
		return 1.0
	}
	tokA := filterStopTokens(strings.Fields(na))
	tokB := filterStopTokens(strings.Fields(nb))
	if len(tokA) == 0 || len(tokB) == 0 {
		return 0
	}
	setA := map[string]bool{}
	setB := map[string]bool{}
	for _, t := range tokA {
		setA[t] = true
	}
	for _, t := range tokB {
		setB[t] = true
	}
	inter := 0
	for t := range setA {
		if setB[t] {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	jaccard := 0.0
	if union > 0 {
		jaccard = float64(inter) / float64(union)
	}
	// Containment helps detect near-duplicate titles with a short suffix/prefix.
	minLen := len(setA)
	if len(setB) < minLen {
		minLen = len(setB)
	}
	containment := float64(inter) / float64(minLen)

	// Word-bigram Dice
	biA := makeBigrams(tokA)
	biB := makeBigrams(tokB)
	dice := jaccard
	if len(biA) > 0 && len(biB) > 0 {
		biInter := 0
		for bg := range biA {
			if biB[bg] {
				biInter++
			}
		}
		dice = (2.0 * float64(biInter)) / float64(len(biA)+len(biB))
	}
	return 0.45*jaccard + 0.35*dice + 0.20*containment
}

func filterStopTokens(tokens []string) []string {
	stops := map[string]bool{
		"cach": true, "huong": true, "dan": true, "cho": true, "va": true, "khi": true,
		"la": true, "gi": true, "how": true, "to": true, "the": true, "in": true, "of": true, "for": true,
	}
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if len(t) >= 2 && !stops[t] {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return tokens
	}
	return out
}

func makeBigrams(tokens []string) map[string]bool {
	out := map[string]bool{}
	for i := 0; i+1 < len(tokens); i++ {
		out[tokens[i]+" "+tokens[i+1]] = true
	}
	return out
}

func serpURLOverlap(a, b []string) float64 {
	setA := map[string]bool{}
	for _, u := range a {
		if n := normalizeURLKey(u); n != "" {
			setA[n] = true
		}
	}
	setB := map[string]bool{}
	for _, u := range b {
		if n := normalizeURLKey(u); n != "" {
			setB[n] = true
		}
	}
	if len(setA) == 0 || len(setB) == 0 {
		return 0
	}
	inter := 0
	for u := range setA {
		if setB[u] {
			inter++
		}
	}
	minLen := len(setA)
	if len(setB) < minLen {
		minLen = len(setB)
	}
	return float64(inter) / float64(minLen)
}

func normalizeURLKey(raw string) string {
	s := strings.TrimRight(strings.ToLower(strings.TrimSpace(raw)), "/")
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		s = s[:idx]
	}
	return s
}

// SelectTopicsPure applies Section 3 rules deterministically:
//   - Score >= 75 -> eligible pool; 60-74 -> backlog (only used if no >=75 remain); <60 -> ignored/rejected
//   - Pinned topics prioritized first
//   - Until Day 60: ensure every cluster with an eligible topic gets >= 1 article/week,
//     then allocate 70% of slots to highest score and 30% to least-covered cluster
//   - >= 85% similarity to an existing article turns the pick into an "update_existing" task
func SelectTopicsPure(
	cfg Settings,
	slots int,
	daysSinceLaunch int,
	candidates []TopicCandidate,
	existingArticles []ExistingArticleRef,
	clusterTotalCount map[uuid.UUID]int,
	clusterWeekCount map[uuid.UUID]int,
) []SelectedWorkItem {
	if slots <= 0 || len(candidates) == 0 {
		return nil
	}

	var primary []TopicCandidate
	var backlog []TopicCandidate
	for _, c := range candidates {
		if c.Blocked || c.Skipped || !c.GatesPassed {
			continue
		}
		if c.Status == "rejected" || c.Status == "merged" {
			continue
		}
		if c.Score >= cfg.EligibleScoreMin {
			primary = append(primary, c)
		} else if c.Score >= cfg.BacklogScoreMin {
			backlog = append(backlog, c)
		}
	}

	// Only fall back to 60-74 backlog when NO >=75 items remain.
	pool := primary
	usingBacklog := false
	if len(pool) == 0 {
		pool = backlog
		usingBacklog = true
	}
	if len(pool) == 0 {
		return nil
	}

	sortByScore := func(list []TopicCandidate) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Pinned != list[j].Pinned {
				return list[i].Pinned
			}
			return list[i].Score > list[j].Score
		})
	}
	sortByScore(pool)

	pickedIDs := map[uuid.UUID]bool{}
	selected := make([]SelectedWorkItem, 0, slots)

	// Helper to convert a TopicCandidate into a SelectedWorkItem, applying >=85% internal dedupe.
	makeItem := func(c TopicCandidate, reason string) SelectedWorkItem {
		if usingBacklog {
			reason += " (dùng hàng chờ 60–74 do hết chủ đề >=75)"
		}
		if c.Pinned {
			reason = "Chủ đề được ghim · " + reason
		}
		// Check pre-linked update target or compute similarity against existing articles.
		if c.UpdateTargetArticleID != nil {
			idCopy := *c.UpdateTargetArticleID
			tidCopy := c.ID
			return SelectedWorkItem{
				Kind:            "update_existing",
				TopicID:         &tidCopy,
				ArticleID:       &idCopy,
				ClusterID:       c.ClusterID,
				ClusterSlug:     c.ClusterSlug,
				Title:           c.CanonicalQueryVI,
				Score:           c.Score,
				SelectionReason: reason + " · Trùng >=85% bài cũ → cập nhật bài sẵn có",
			}
		}
		var bestArt *ExistingArticleRef
		bestSim := 0.0
		for i := range existingArticles {
			sim := ComputeTopicArticleSimilarity(c.CanonicalQueryVI, c.SERPURLs, existingArticles[i].Title, existingArticles[i].QueryKey, existingArticles[i].SERPURLs)
			if sim > bestSim {
				bestSim = sim
				bestArt = &existingArticles[i]
			}
		}
		tidCopy := c.ID
		if bestArt != nil && bestSim >= cfg.DedupeSimilarityThreshold {
			aidCopy := bestArt.ID
			return SelectedWorkItem{
				Kind:            "update_existing",
				TopicID:         &tidCopy,
				ArticleID:       &aidCopy,
				ClusterID:       c.ClusterID,
				ClusterSlug:     c.ClusterSlug,
				Title:           c.CanonicalQueryVI,
				Score:           c.Score,
				SelectionReason: reason + " · Trùng >=85% bài sẵn có → tác vụ cập nhật",
				Similarity:      bestSim,
			}
		}
		return SelectedWorkItem{
			Kind:            "new_article",
			TopicID:         &tidCopy,
			ClusterID:       c.ClusterID,
			ClusterSlug:     c.ClusterSlug,
			Title:           c.CanonicalQueryVI,
			Score:           c.Score,
			SelectionReason: reason,
		}
	}

	simClusterTotal := map[uuid.UUID]int{}
	for k, v := range clusterTotalCount {
		simClusterTotal[k] = v
	}
	simClusterWeek := map[uuid.UUID]int{}
	for k, v := range clusterWeekCount {
		simClusterWeek[k] = v
	}

	// 1. Pinned topics always go first.
	for _, c := range pool {
		if len(selected) >= slots {
			break
		}
		if c.Pinned && !pickedIDs[c.ID] {
			pickedIDs[c.ID] = true
			selected = append(selected, makeItem(c, "Ưu tiên chủ đề ghim"))
			simClusterTotal[c.ClusterID]++
			simClusterWeek[c.ClusterID]++
		}
	}

	// 2. Weekly cluster floor (until Day 60): each cluster gets >= 1 article/week if it has an eligible topic.
	if daysSinceLaunch <= cfg.ClusterBalanceUntilDay && cfg.ClusterWeeklyMinArticles > 0 {
		for len(selected) < slots {
			var floorPick *TopicCandidate
			for i := range pool {
				c := &pool[i]
				if pickedIDs[c.ID] {
					continue
				}
				if simClusterWeek[c.ClusterID] < cfg.ClusterWeeklyMinArticles {
					if floorPick == nil || simClusterTotal[c.ClusterID] < simClusterTotal[floorPick.ClusterID] ||
						(simClusterTotal[c.ClusterID] == simClusterTotal[floorPick.ClusterID] && c.Score > floorPick.Score) {
						floorPick = c
					}
				}
			}
			if floorPick == nil {
				break
			}
			pickedIDs[floorPick.ID] = true
			selected = append(selected, makeItem(*floorPick, "Đảm bảo >=1 bài/tuần cho cụm ít phủ"))
			simClusterTotal[floorPick.ClusterID]++
			simClusterWeek[floorPick.ClusterID]++
		}
	}

	// 3. Remaining slots: until Day 60, split 70% highest score / 30% least-covered cluster.
	// Using deterministic cumulative ratio so even with 1-2 slots/day across days it balances cleanly.
	totalExisting := 0
	for _, cnt := range simClusterTotal {
		totalExisting += cnt
	}
	for len(selected) < slots {
		chooseLeastCovered := false
		if daysSinceLaunch <= cfg.ClusterBalanceUntilDay {
			slotIndex := (totalExisting + len(selected)) % 10
			// Slots 0..6 (70%) -> highest score; slots 7..9 (30%) -> least-covered cluster.
			highCut := cfg.HighScoreRatioPct / 10
			if highCut < 1 {
				highCut = 7
			}
			if slotIndex >= highCut {
				chooseLeastCovered = true
			}
		}

		var pick *TopicCandidate
		if chooseLeastCovered {
			for i := range pool {
				c := &pool[i]
				if pickedIDs[c.ID] {
					continue
				}
				if pick == nil || simClusterTotal[c.ClusterID] < simClusterTotal[pick.ClusterID] ||
					(simClusterTotal[c.ClusterID] == simClusterTotal[pick.ClusterID] && c.Score > pick.Score) {
					pick = c
				}
			}
		} else {
			for i := range pool {
				c := &pool[i]
				if !pickedIDs[c.ID] {
					pick = c
					break
				}
			}
		}
		if pick == nil {
			break
		}
		pickedIDs[pick.ID] = true
		reason := "Điểm SEO cao nhất (nhánh 70%)"
		if chooseLeastCovered {
			reason = "Cụm ít bài nhất (nhánh 30% cân bằng)"
		}
		selected = append(selected, makeItem(*pick, reason))
		simClusterTotal[pick.ClusterID]++
		simClusterWeek[pick.ClusterID]++
	}

	return selected
}

// LoadSelectionState loads scored topic candidates, existing articles, and
// per-cluster counts from PostgreSQL for topic selection.
func (s *Service) LoadSelectionState(ctx context.Context, siteID uuid.UUID) (
	[]TopicCandidate,
	[]ExistingArticleRef,
	map[uuid.UUID]int,
	map[uuid.UUID]int,
	error,
) {
	candidates := []TopicCandidate{}
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.cluster_id, c.slug, c.name, t.canonical_query_vi, t.original_question,
		       COALESCE(sa.total_score, 0)::int, t.status, COALESCE(sa.gates_passed, false),
		       t.pinned, t.skipped, t.blocked, t.update_target_article_id,
		       CASE WHEN COALESCE(sa.breakdown_json::text, '') ILIKE '%demo_mock%' THEN '[]'::jsonb ELSE COALESCE(sa.serp_snapshot_json, '[]'::jsonb) END
		FROM topics t
		JOIN clusters c ON c.id = t.cluster_id
		LEFT JOIN seo_analyses sa ON sa.topic_id = t.id
		LEFT JOIN articles a ON a.topic_id = t.id
		WHERE t.site_id = $1
		  AND t.status NOT IN ('rejected', 'merged')
		  AND a.id IS NULL
		  AND sa.topic_id IS NOT NULL
		ORDER BY t.pinned DESC, COALESCE(sa.total_score, 0) DESC, t.created_at ASC
	`, siteID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c TopicCandidate
		var serpRaw []byte
		if rows.Scan(&c.ID, &c.ClusterID, &c.ClusterSlug, &c.ClusterName, &c.CanonicalQueryVI, &c.OriginalQuestion,
			&c.Score, &c.Status, &c.GatesPassed, &c.Pinned, &c.Skipped, &c.Blocked, &c.UpdateTargetArticleID, &serpRaw) == nil {
			var snaps []scoring.SERPResult
			_ = json.Unmarshal(serpRaw, &snaps)
			for _, sn := range snaps {
				if sn.URL != "" {
					c.SERPURLs = append(c.SERPURLs, sn.URL)
				}
			}
			candidates = append(candidates, c)
		}
	}

	existing := []ExistingArticleRef{}
	arows, err := s.pool.Query(ctx, `
		SELECT a.id, a.topic_id, a.cluster_id, a.title, a.slug, COALESCE(t.canonical_query_vi, ''),
		       CASE WHEN COALESCE(sa.breakdown_json::text, '') ILIKE '%demo_mock%' THEN '[]'::jsonb ELSE COALESCE(sa.serp_snapshot_json, '[]'::jsonb) END
		FROM articles a
		LEFT JOIN topics t ON t.id = a.topic_id
		LEFT JOIN seo_analyses sa ON sa.topic_id = a.topic_id
		WHERE a.site_id = $1 AND a.rejected_mode = ''
	`, siteID)
	if err == nil {
		defer arows.Close()
		for arows.Next() {
			var ref ExistingArticleRef
			var serpRaw []byte
			if arows.Scan(&ref.ID, &ref.TopicID, &ref.ClusterID, &ref.Title, &ref.Slug, &ref.QueryKey, &serpRaw) == nil {
				var snaps []scoring.SERPResult
				_ = json.Unmarshal(serpRaw, &snaps)
				for _, sn := range snaps {
					if sn.URL != "" {
						ref.SERPURLs = append(ref.SERPURLs, sn.URL)
					}
				}
				existing = append(existing, ref)
			}
		}
	}

	clusterTotal := map[uuid.UUID]int{}
	clusterWeek := map[uuid.UUID]int{}
	crows, err := s.pool.Query(ctx, `
		SELECT c.id,
		       COUNT(a.id) FILTER (WHERE a.status = 'published' AND a.rejected_mode = '')::int,
		       COUNT(a.id) FILTER (WHERE a.status = 'published' AND a.rejected_mode = '' AND a.published_at >= NOW() - INTERVAL '7 days')::int
		FROM clusters c
		LEFT JOIN articles a ON a.cluster_id = c.id
		WHERE c.site_id = $1
		GROUP BY c.id
	`, siteID)
	if err == nil {
		defer crows.Close()
		for crows.Next() {
			var cid uuid.UUID
			var tot, wk int
			if crows.Scan(&cid, &tot, &wk) == nil {
				clusterTotal[cid] = tot
				clusterWeek[cid] = wk
			}
		}
	}

	return candidates, existing, clusterTotal, clusterWeek, nil
}
