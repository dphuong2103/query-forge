package media

import (
	"strings"
	"testing"
)

func TestExtractArticleStepsAndRenderSVG(t *testing.T) {
	md := `## 1. Kiểm tra thông báo từ Etsy
Mở email từ **Etsy Trust & Safety** hoặc vào mục **Account Settings** để xem lý do tạm khóa.

## 2. Chuẩn bị hồ sơ xác minh
Chuẩn bị CCCD/hộ chiếu, sao kê ngân hàng trùng tên và hóa đơn nguồn hàng nếu có.

## 3. Gửi đơn kháng nghị chính thức
Truy cập [Etsy Appeal Center](https://help.etsy.com/hc/en-gb/articles/6298920789271) để gửi yêu cầu mở khóa.

## Claims-to-Sources
| Claim | Source URL |
|---|---|
| Test | https://help.etsy.com |
`
	steps := ExtractArticleSteps(md)
	if len(steps) != 3 {
		t.Fatalf("expected 3 steps (ignoring Claims-to-Sources), got %d: %+v", len(steps), steps)
	}
	if steps[0].Title != "Kiểm tra thông báo từ Etsy" {
		t.Fatalf("unexpected step 0 title: %q", steps[0].Title)
	}
	if !strings.Contains(steps[2].Summary, "Etsy Appeal Center") || strings.Contains(steps[2].Summary, "https://") {
		t.Fatalf("expected markdown link stripped cleanly, got: %q", steps[2].Summary)
	}

	svg, w, h := RenderStepDiagramSVG("Tài khoản Etsy bị khóa: Cách kiểm tra & khôi phục", steps)
	if w != 1200 || h <= 300 {
		t.Fatalf("unexpected svg dimensions: %dx%d", w, h)
	}
	s := string(svg)
	if !strings.Contains(s, "TÓM TẮT QUY TRÌNH THỰC HIỆN") || !strings.Contains(s, "&amp;") {
		t.Fatalf("expected escaped Vietnamese SVG content")
	}
}
