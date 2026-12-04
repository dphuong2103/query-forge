package media

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

type DiagramStep struct {
	Title   string
	Summary string
}

var (
	mdLinkRe       = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	mdFormattingRe = regexp.MustCompile("[*_`~]+")
	leadingNumRe   = regexp.MustCompile(`^(?:(?:Bước|Step)\s*\d+\s*[:.\-–—]\s*|\d+[.)]\s*)`)
)

// ExtractArticleSteps parses up to 6 main H2 (##) sections from article Markdown
// into concise step titles and one-line summaries for a visual roadmap diagram.
func ExtractArticleSteps(bodyMarkdown string) []DiagramStep {
	lines := strings.Split(strings.ReplaceAll(bodyMarkdown, "\r\n", "\n"), "\n")
	var steps []DiagramStep
	var cur *DiagramStep
	inCodeBlock := false

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
			continue
		}
		if inCodeBlock {
			continue
		}
		if strings.HasPrefix(trimmed, "## ") && !strings.HasPrefix(trimmed, "###") {
			heading := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			lower := strings.ToLower(heading)
			if strings.Contains(lower, "claims-to-sources") ||
				strings.Contains(lower, "nguồn tham khảo") ||
				strings.Contains(lower, "câu hỏi thường gặp") {
				cur = nil
				continue
			}
			cleanTitle := strings.TrimSpace(leadingNumRe.ReplaceAllString(stripMarkdownInline(heading), ""))
			if cleanTitle == "" {
				cleanTitle = stripMarkdownInline(heading)
			}
			steps = append(steps, DiagramStep{Title: truncateClean(cleanTitle, 72)})
			cur = &steps[len(steps)-1]
			if len(steps) >= 6 {
				// Keep reading summary for step 6, stop adding new headings after.
				continue
			}
			continue
		}
		if cur != nil && cur.Summary == "" && trimmed != "" &&
			!strings.HasPrefix(trimmed, "#") &&
			!strings.HasPrefix(trimmed, "![") &&
			!strings.HasPrefix(trimmed, "|") &&
			!strings.HasPrefix(trimmed, "---") {
			line := strings.TrimLeft(trimmed, "-*•> ")
			line = leadingNumRe.ReplaceAllString(line, "")
			line = stripMarkdownInline(line)
			if len([]rune(line)) >= 12 {
				cur.Summary = truncateClean(line, 108)
			}
		}
	}

	if len(steps) > 6 {
		steps = steps[:6]
	}
	return steps
}

// RenderStepDiagramSVG builds a crisp, Retina-sharp editorial step-by-step SVG
// diagram styled in Hỏi Đúng Chỗ's paper/ink/brick-red palette. All text is
// strictly XML-escaped and contains no scripts or external references.
func RenderStepDiagramSVG(articleTitle string, steps []DiagramStep) ([]byte, int, int) {
	const (
		width      = 1200
		padX       = 56
		headerH    = 136
		rowH       = 96
		rowGap     = 18
		footerH    = 58
	)
	if len(steps) == 0 {
		steps = []DiagramStep{{Title: truncateClean(articleTitle, 72), Summary: "Thực hiện lần lượt theo hướng dẫn chi tiết bên dưới."}}
	}

	height := headerH + len(steps)*rowH + (len(steps)-1)*rowGap + footerH + 24

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		width, height, width, height, html.EscapeString("Sơ đồ quy trình: "+articleTitle))
	b.WriteString("\n")
	b.WriteString(`<defs><style>`)
	b.WriteString(`text { font-family: Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif; }`)
	b.WriteString(`</style></defs>`)
	b.WriteString("\n")

	// Warm paper background + 1px editorial frame
	fmt.Fprintf(&b, `<rect x="1" y="1" width="%d" height="%d" rx="12" fill="#FBFAF7" stroke="#E6E3DC" stroke-width="2"/>`, width-2, height-2)
	b.WriteString("\n")

	// Kicker + Title
	fmt.Fprintf(&b, `<text x="%d" y="46" font-size="13" font-weight="700" letter-spacing="1.6" fill="#B33A1F">TÓM TẮT QUY TRÌNH THỰC HIỆN</text>`, padX)
	b.WriteString("\n")
	fmt.Fprintf(&b, `<text x="%d" y="88" font-size="28" font-weight="700" fill="#141414">%s</text>`, padX, html.EscapeString(truncateClean(articleTitle, 64)))
	b.WriteString("\n")
	fmt.Fprintf(&b, `<line x1="%d" y1="114" x2="%d" y2="114" stroke="#E6E3DC" stroke-width="1.5"/>`, padX, width-padX)
	b.WriteString("\n")

	// Vertical connector rail behind step circles
	if len(steps) > 1 {
		firstCY := headerH + rowH/2
		lastCY := headerH + (len(steps)-1)*(rowH+rowGap) + rowH/2
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#D8D3C8" stroke-width="2.5" stroke-dasharray="5 5"/>`,
			padX+24, firstCY, padX+24, lastCY)
		b.WriteString("\n")
	}

	// Step cards
	for i, st := range steps {
		y := headerH + i*(rowH+rowGap)
		cy := y + rowH/2
		cx := padX + 24

		// Numbered brick-red badge
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="22" fill="#B33A1F"/>`, cx, cy)
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" font-size="15" font-weight="700" fill="#FBFAF7">%02d</text>`, cx, cy+5, i+1)
		b.WriteString("\n")

		// Step content card
		cardX := padX + 68
		cardW := width - padX - cardX
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="10" fill="#FFFFFF" stroke="#E6E3DC" stroke-width="1.5"/>`,
			cardX, y, cardW, rowH)
		b.WriteString("\n")

		if st.Summary != "" {
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="19" font-weight="700" fill="#141414">%s</text>`,
				cardX+24, y+38, html.EscapeString(st.Title))
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="15" fill="#5C5C5C">%s</text>`,
				cardX+24, y+68, html.EscapeString(st.Summary))
		} else {
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="19" font-weight="700" fill="#141414">%s</text>`,
				cardX+24, cy+6, html.EscapeString(st.Title))
		}
		b.WriteString("\n")
	}

	// Editorial footer
	footerY := height - 24
	fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="13" font-weight="600" fill="#5C5C5C">Hỏi Đúng Chỗ · hoidungcho.com</text>`, padX, footerY)
	fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="end" font-size="13" fill="#8A857C">Sơ đồ %d bước thực hiện</text>`, width-padX, footerY, len(steps))
	b.WriteString("\n</svg>\n")

	return []byte(b.String()), width, height
}

func stripMarkdownInline(s string) string {
	s = mdLinkRe.ReplaceAllString(s, "$1")
	s = mdFormattingRe.ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}

func truncateClean(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	cut := string(r[:maxRunes-1])
	if idx := strings.LastIndex(cut, " "); idx > maxRunes/2 {
		cut = cut[:idx]
	}
	return strings.TrimRight(cut, ".,;:- ") + "…"
}
