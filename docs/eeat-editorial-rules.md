# Quy tắc Biên tập & E-E-A-T — Hỏi Đúng Chỗ (`hoidungcho.com`)

## 1. Thương hiệu & Phạm vi nội dung
- **Thương hiệu:** Hỏi Đúng Chỗ (`hoidungcho.com`).
- **Trục chủ đề chính:** Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ tại Việt Nam.
- **4 chuyên mục chính:**
  1. `Email & Workspace` (`/email-workspace`)
  2. `Bán hàng quốc tế` (`/ban-hang-quoc-te`)
  3. `Tự động hoá` (`/tu-dong-hoa`)
  4. `WordPress & Hosting` (`/wordpress-hosting`)
- **Giới hạn YMYL (Fail-closed):** Từ chối mọi chủ đề y tế, tư vấn pháp lý, kê khai thuế/kế toán, đầu tư tài chính cá nhân, hồ sơ visa/nhập cư trước mọi bước gọi SERP có phí hoặc nghiên cứu.

## 2. Chuẩn mực E-E-A-T trên mỗi bài viết
1. **Dòng thông tin kiểm chứng (Meta line):**
   - Hiển thị đúng 1 dòng dưới sapo: `Cập nhật dd/mm/yyyy · Người viết: … · Người duyệt: … · Đã kiểm chứng · Báo lỗi`.
   - Tên người viết và người duyệt đều liên kết tới `/gioi-thieu`.
   - Nhãn `"Đã kiểm chứng"` chỉ xuất hiện **duy nhất 1 lần** trên mỗi bài, dạng văn bản thường (không làm huy hiệu/badge).
   - `dateModified` trong schema `Article` bắt buộc khớp chính xác với ngày hiển thị.
2. **Thứ tự cấu trúc bài viết bắt buộc:**
   - Category kicker → Tiêu đề H1 (Newsreader) → Standfirst → Meta line → Ảnh bìa typographic (`>=1200px`) → `Trả lời nhanh` → Nội dung từng bước (số bước Newsreader lớn, tách bằng đường hairline 1px) → `Phạm vi & Giới hạn` → `Nguồn tham khảo` (kèm ngày truy cập) → Công khai liên kết tiếp thị (nếu có) → Dấu chấm đỏ kết bài (sau dấu chấm câu cuối, cách 1 khoảng trắng) → `THẢO LUẬN` → `Bài viết liên quan`.
3. **Không dùng mục "Lịch sử cập nhật" & không tách riêng hộp "Báo lỗi nội dung":**
   - Mục `"Lịch sử cập nhật"` đã được loại bỏ hoàn toàn trên trang bài viết công khai; chỉ giữ ngày cập nhật mới nhất ở dòng meta line.
   - Cơ chế báo lỗi được hợp nhất vào mục `THẢO LUẬN` cuối bài (nhấn `"Báo lỗi"` ở dòng meta line sẽ cuộn xuống form thảo luận và chọn sẵn `"Báo nội dung sai hoặc đã cũ"`).

## 3. Hệ thống Thảo luận & Phản hồi độc giả (Tự xây dựng)
- Không dùng nền tảng bình luận bên thứ ba (Disqus, Facebook Comments, Giscus).
- Không yêu cầu đăng nhập; form gồm: nội dung (bắt buộc), tên hiển thị (bắt buộc), email (tùy chọn — không bao giờ hiển thị công khai, chỉ dùng để báo khi có trả lời), chọn mục đích `"Hỏi thêm"` hoặc `"Báo nội dung sai hoặc đã cũ"`.
- Mọi bình luận mặc định ở trạng thái **chờ duyệt (`pending`)** trước khi hiển thị; bảo vệ chống spam bằng honeypot + giới hạn tần suất theo IP băm + Cloudflare Turnstile; liên kết trong bình luận gắn `rel="ugc nofollow"`.
- **Định tuyến vào pipeline:**
  - `"Hỏi thêm"` → tự động tạo mục mới trong hàng đợi câu hỏi (`topics`) với `source = 'comment'`.
  - `"Báo nội dung sai hoặc đã cũ"` → tự động tạo mục mới trong hàng đợi kiểm chứng bài viết (`error_reports`).
- **Hiển thị phản hồi tòa soạn:**
  - Phản hồi của biên tập viên thụt lề với đường kẻ dọc mảnh bên trái và nhãn `"Hỏi Đúng Chỗ trả lời"`.
  - Khi góp ý của độc giả dẫn tới việc chỉnh sửa bài viết, biên tập viên bật nhãn văn bản `"Đã cập nhật vào bài"` trên bình luận đó và cập nhật lại ngày `Cập nhật dd/mm/yyyy` của bài.

## 4. Hình ảnh & Truyền thông kỹ thuật
- Không dùng ảnh stock, không dùng ảnh do AI tạo, không dùng logo thương hiệu bên thứ ba, không nhúng ảnh base64 trong HTML.
- Ảnh bìa bài viết được tạo tự động dạng typographic theo đúng hệ thiết kế (nền giấy `#FBFAF7`, chữ Newsreader, dấu chấm đỏ `#B33A1F`), xuất tệp tĩnh OG `1200×630` và WebP `>=1200px` cho Google Discover (`max-image-preview:large`).
- Ảnh trong bài chỉ sử dụng ảnh chụp màn hình thật có chú thích viền/số bước đỏ gạch hoặc sơ đồ đường nét mảnh 1px cùng bảng màu, luôn khai báo `width`/`height`, lazy-load (trừ ảnh bìa đầu trang), và `alt` tiếng Việt mô tả đúng nội dung.

## 5. Vận hành & Ngưỡng lập chỉ mục
- Tần suất mục tiêu: `1–1.5 bài/ngày`, trần cứng `5 bài/ngày`, `auto_publish = false`.
- Chuyên mục (hub) chỉ mở lập chỉ mục và đưa vào `sitemap.xml` khi đạt `>= 5` bài viết đã xuất bản; dưới 5 bài bắt buộc gắn `noindex, follow`.
- Đánh giá Day 60 chỉ cho phép quyết định `SCALE` hoặc `WATCH` (chỉ số dẫn dắt trên bài `>= 21 ngày`, không `KILL`); Day 90 cho phép `SCALE / WATCH / KILL` (trên bài `>= 30 ngày`).
