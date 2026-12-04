# Toàn bộ văn bản giao diện (UI Copy) — Hỏi Đúng Chỗ (`hoidungcho.com`)

> Tài liệu này liệt kê **toàn bộ chữ hiển thị trên giao diện công khai** (không bao gồm nội dung thân bài viết) để rà soát và trau chuốt tiếng Việt tự nhiên nhất.
> Mỗi mục có mã định danh (`ID`) và đường dẫn tệp nguồn để có thể đối chiếu và cập nhật ngược lại mã nguồn nhanh chóng.

---

## 1. Thương hiệu, Mô tả chung & Metadata toàn trang
*Nguồn: `web/src/app/layout.tsx`, `web/src/app/rss.xml/route.ts`, `cmd/seed/main.go`, `web/src/lib/api.ts`*

- **`brand.name`**: `Hỏi Đúng Chỗ`
- **`brand.umbrella`**: `Công cụ số và hướng dẫn vận hành thực tế`
- **`meta.default_title`**: `Hỏi Đúng Chỗ — Hướng dẫn sử dụng công cụ số`
- **`meta.default_description`**: `Hướng dẫn bằng tiếng Việt về công cụ số, có đối chiếu với tài liệu chính thức.`
- **`meta.og_image_alt`**: `Hỏi Đúng Chỗ — Hướng dẫn thực tế dựa trên tài liệu chính thức`
- **`a11y.skip_to_content`**: `Chuyển đến nội dung chính`

---

## 2. Tên & Mô tả 4 chuyên mục
*Nguồn: `cmd/seed/main.go`, `web/src/lib/api.ts`*

| ID | Tên chuyên mục | Mô tả 1 câu (DB seed) | Mô tả dự phòng (`lib/api.ts`) |
| --- | --- | --- | --- |
| `cat.email` | `Email & Workspace` | `Thiết lập email tên miền riêng với Google Workspace, Microsoft 365 và cấu hình SPF/DKIM/DMARC.` | `Cấu hình DNS để xác thực email, chuyển hộp thư doanh nghiệp và khắc phục lỗi gửi nhận.` |
| `cat.intl` | `Bán hàng quốc tế` | `Hướng dẫn thiết lập và vận hành tài khoản bán hàng quốc tế với Etsy, Shopify và Payoneer.` | `Xác minh tài khoản, xử lý khoản thanh toán bị giữ và vận hành gian hàng quốc tế.` |
| `cat.auto` | `Tự động hoá` | `Google Sheets, Apps Script, Excel, Notion, Make/n8n cho công việc kinh doanh và vận hành.` | `Kịch bản Apps Script, tối ưu Google Sheets và tự động hoá quy trình làm việc nội bộ.` |
| `cat.wp` | `WordPress & Hosting` | `Quản trị WordPress và Nginx/MariaDB, cấu hình DNS trên Cloudflare, sao lưu và cải thiện tốc độ website.` | `Xử lý lỗi cơ sở dữ liệu, cấu hình Nginx và SSL của Cloudflare, bảo trì máy chủ web.` |

---

## 3. Header, Trình đơn di động & Footer
*Nguồn: `web/src/components/PublicHeader.tsx`, `web/src/components/PublicLayout.tsx`*

### Header & Mobile Menu
- **`header.nav_aria`**: `Điều hướng chuyên mục`
- **`header.search_aria`**: `Tìm kiếm hướng dẫn`
- **`header.menu_open_aria`**: `Mở menu`
- **`header.menu_close`**: `Đóng`
- **`header.menu_dialog_aria`**: `Menu điều hướng`
- **`header.mobile_group_categories`**: `Chuyên mục`
- **`header.mobile_group_editorial`**: `Tòa soạn`
- **`header.mobile_link_search`**: `Tìm kiếm`
- **`header.mobile_link_about`**: `Giới thiệu & Kiểm chứng`
- **`header.mobile_link_policy`**: `Chính sách biên tập`
- **`header.mobile_link_contact`**: `Liên hệ`

### Footer
- **`footer.copyright`**: `© 2026 Hỏi Đúng Chỗ (hoidungcho.com) — Công cụ số và hướng dẫn vận hành thực tế.`
- **`footer.nav_aria`**: `Liên kết chân trang`
- **`footer.link_about`**: `Giới thiệu`
- **`footer.link_policy`**: `Chính sách biên tập`
- **`footer.link_affiliate`**: `Công khai liên kết tiếp thị`
- **`footer.link_privacy`**: `Bảo mật`
- **`footer.link_contact`**: `Liên hệ`
- **`footer.link_rss`**: `RSS`

---

## 4. Trang chủ (`/`)
*Nguồn: `web/src/app/page.tsx`*

- **`home.meta_title`**: `Hỏi Đúng Chỗ — Hướng dẫn sử dụng công cụ số`
- **`home.meta_description`**: `Hướng dẫn kỹ thuật bằng tiếng Việt về cách sử dụng công cụ số, có đối chiếu với tài liệu chính thức.`
- **`home.sr_h1`**: `Hỏi Đúng Chỗ — Hướng dẫn kỹ thuật và xử lý sự cố khi dùng công cụ số`
- **`home.intro`**: `Hướng dẫn xử lý lỗi khi dùng email tên miền, công cụ bán hàng quốc tế, tự động hoá và WordPress. Biên tập viên đối chiếu từng bài với tài liệu chính thức và kiểm chứng trước khi đăng.`
- **`home.featured_meta`**: `Cập nhật {dd/mm/yyyy} · Đã kiểm chứng`
- **`home.cover_alt_prefix`**: `Ảnh bìa hướng dẫn: {title}`
- **`home.curated_heading`**: `Bài viết tuyển chọn`
- **`home.curated_sub`**: `Vấn đề thường gặp nhất`
- **`home.item_updated`**: `Cập nhật {dd/mm/yyyy}`
- **`home.categories_heading`**: `Theo chuyên mục`
- **`home.categories_sub`**: `4 nhóm hướng dẫn`
- **`home.category_empty`**: `Chúng tôi đang biên tập và kiểm chứng bài hướng dẫn cho chuyên mục này.`
- **`home.category_view_all`**: `Xem tất cả →`
- **`home.verify_heading`**: `Cách chúng tôi kiểm chứng`
- **`home.verify_link`**: `Xem quy trình kiểm chứng trên trang Giới thiệu →`
- **`home.verify_01_title`**: `Chọn vấn đề thực tế`
- **`home.verify_01_desc`**: `Chúng tôi chọn những lỗi cụ thể khi người dùng sử dụng công cụ số.`
- **`home.verify_02_title`**: `Đối chiếu tài liệu gốc`
- **`home.verify_02_desc`**: `Mỗi thông số và bước cấu hình đều có nguồn chính thức kèm ngày truy cập.`
- **`home.verify_03_title`**: `Biên tập viên rà soát`
- **`home.verify_03_desc`**: `Người duyệt rà soát từng bài trước khi đăng và kiểm tra xem bài đã nêu rõ phạm vi áp dụng chưa.`

---

## 5. Trang chuyên mục (`/[cluster]`)
*Nguồn: `web/src/app/[cluster]/page.tsx`*

- **`cluster.not_found_title`**: `Không tìm thấy chuyên mục — Hỏi Đúng Chỗ`
- **`cluster.page_title_paged`**: `{cluster_name} — Trang {page}`
- **`cluster.breadcrumb_home`**: `Trang chủ`
- **`cluster.kicker`**: `Chuyên mục`
- **`cluster.count`**: `{total} bài hướng dẫn đã kiểm chứng`
- **`cluster.empty`**: `Chúng tôi đang chuẩn bị bài hướng dẫn cho chuyên mục này. Bài sẽ được đăng sau khi đối chiếu với tài liệu chính thức.`
- **`cluster.pagination_aria`**: `Phân trang chuyên mục`
- **`cluster.pagination_prev`**: `← Trang trước`
- **`cluster.pagination_status`**: `Trang {page} / {total_pages}`
- **`cluster.pagination_next`**: `Trang sau →`

---

## 6. Trang chi tiết bài viết (`/[cluster]/[slug]`)
*Nguồn: `web/src/app/[cluster]/[slug]/page.tsx`, `web/src/components/CodeBlock.tsx`, `web/src/components/SafeMarkdown.tsx`*

- **`article.not_found_title`**: `Không tìm thấy bài viết — Hỏi Đúng Chỗ`
- **`article.cover_alt_prefix`**: `Ảnh bìa hướng dẫn: {title}`
- **`article.meta_updated`**: `Cập nhật {dd/mm/yyyy}`
- **`article.meta_author`**: `Người viết: {author_name}`
- **`article.meta_reviewer`**: `Người duyệt: {reviewer_name}`
- **`article.meta_verified`**: `Đã kiểm chứng`
- **`article.meta_report`**: `Báo lỗi`
- **`article.toc_title`**: `Mục lục`
- **`article.toc_aria`**: `Mục lục bài viết`
- **`article.tldr_heading`**: `Trả lời nhanh`
- **`article.faq_heading`**: `Câu hỏi thường gặp`
- **`article.scope_heading`**: `Phạm vi & Giới hạn`
- **`article.refs_heading`**: `Nguồn tham khảo`
- **`article.refs_accessed`**: `Truy cập: {dd/mm/yyyy}`
- **`article.affiliate_heading`**: `Công cụ và liên kết tiếp thị`
- **`article.affiliate_disclosure`**: `Chúng tôi có thể nhận một khoản hoa hồng nhỏ từ một số liên kết tiếp thị ở trên. Khoản này không làm tăng chi phí của bạn hay ảnh hưởng đến kết quả kiểm chứng kỹ thuật (xem chính sách).`
- **`article.closing_note_no_affiliate`**: `Khi cập nhật bài, chúng tôi biên tập và đối chiếu nội dung với tài liệu chính thức.`
- **`article.related_heading`**: `Bài viết liên quan`
- **`code.copy`**: `Sao chép`
- **`code.copied`**: `Đã sao chép`
- **`markdown.default_image_alt`**: `Hình minh họa kỹ thuật`

---

## 7. Mục Thảo luận & Bình luận (Giao diện + Thông báo API)
*Nguồn: `web/src/components/DiscussionSection.tsx`, `internal/publishing/comments.go`*

### Giao diện biểu mẫu & danh sách
- **`comments.kicker`**: `Thảo luận`
- **`comments.heading`**: `Bạn vẫn gặp lỗi? Hỏi tiếp ở đây`
- **`comments.note`**: `Bình luận được duyệt trước khi hiển thị.`
- **`comments.type_legend_sr`**: `Loại bình luận`
- **`comments.type_question`**: `Hỏi thêm`
- **`comments.type_error`**: `Báo nội dung sai hoặc đã cũ`
- **`comments.body_label_question`**: `Câu hỏi hoặc tình huống bạn đang gặp *`
- **`comments.body_label_error`**: `Phần hướng dẫn nào chưa đúng hoặc đã thay đổi? *`
- **`comments.body_placeholder_question`**: `Bạn làm đến bước nào và thấy thông báo lỗi gì?`
- **`comments.body_placeholder_error`**: `Ví dụ: Tên mục ở bước 3 trên Google Admin Console đã thay đổi...`
- **`comments.name_label`**: `Tên của bạn *`
- **`comments.name_placeholder`**: `Ví dụ: Anh Tuấn`
- **`comments.email_label`**: `Email (không bắt buộc)`
- **`comments.email_placeholder`**: `email@tenmien.vn`
- **`comments.email_helper`**: `Email chỉ dùng để báo khi có phản hồi và được giữ riêng tư.`
- **`comments.submit`**: `Gửi bình luận`
- **`comments.submitting`**: `Đang gửi...`
- **`comments.rules_link`**: `Quy định duyệt bình luận`
- **`comments.empty`**: `Chưa có bình luận nào. Nếu bạn làm theo hướng dẫn mà vẫn gặp lỗi, hãy để lại câu hỏi ở trên.`
- **`comments.updated_label`**: `· Đã cập nhật vào bài`
- **`comments.site_reply_label`**: `Hỏi Đúng Chỗ trả lời`

### Thông báo phản hồi & báo lỗi từ API
- **`comments.api_success`**: `Chúng tôi đã nhận được bình luận của bạn. Bình luận sẽ hiển thị sau khi được duyệt.`
- **`comments.api_err_generic`**: `Không thể gửi bình luận. Vui lòng thử lại.`
- **`comments.api_err_network`**: `Lỗi kết nối mạng. Vui lòng thử lại sau.`
- **`comments.api_err_invalid_body`**: `Dữ liệu biểu mẫu không hợp lệ.`
- **`comments.api_err_honeypot`**: `Bình luận có dấu hiệu được gửi tự động.`
- **`comments.api_err_name`**: `Vui lòng nhập tên từ 2 đến 80 ký tự.`
- **`comments.api_err_email`**: `Địa chỉ email không hợp lệ.`
- **`comments.api_err_length`**: `Bình luận phải dài từ 8 đến 2.000 ký tự.`
- **`comments.api_err_turnstile_missing`**: `Vui lòng hoàn tất bước xác minh trước khi gửi.`
- **`comments.api_err_turnstile_invalid`**: `Không thể xác minh. Vui lòng thử lại.`
- **`comments.api_err_rate_limit`**: `Bạn gửi bình luận quá nhanh. Vui lòng thử lại sau vài phút.`
- **`comments.api_err_not_found`**: `Không tìm thấy bài viết.`

---

## 8. Trang Tìm kiếm (`/tim-kiem`), Trang Thẻ (`/the/[tag]`) & Trang 404
*Nguồn: `web/src/app/tim-kiem/page.tsx`, `web/src/app/the/[tag]/page.tsx`, `web/src/app/not-found.tsx`*

### Tìm kiếm (`/tim-kiem`)
- **`search.meta_title`**: `Tìm kiếm hướng dẫn`
- **`search.meta_desc`**: `Tìm kiếm bài hướng dẫn theo từ khóa hoặc mã lỗi trên Hỏi Đúng Chỗ.`
- **`search.kicker`**: `Tra cứu`
- **`search.h1`**: `Tìm kiếm hướng dẫn`
- **`search.input_placeholder`**: `Nhập từ khóa, tên dịch vụ hoặc mã lỗi...`
- **`search.submit`**: `Tìm kiếm →`
- **`search.empty`**: `Không tìm thấy bài hướng dẫn phù hợp` (kèm ` cho "{query}"` nếu có từ khóa)

### Trang thẻ (`/the/[tag]`)
- **`tag.meta_title`**: `Chủ đề #{tag}`
- **`tag.meta_desc`**: `Các bài hướng dẫn về #{tag} trên Hỏi Đúng Chỗ.`
- **`tag.breadcrumb_tag`**: `Thẻ`
- **`tag.kicker`**: `Theo từ khóa`
- **`tag.h1`**: `Chủ đề #{tag}`
- **`tag.count`**: `{count} bài viết đã kiểm chứng`
- **`tag.empty`**: `Chưa có bài viết nào được gắn thẻ #{tag}.`

### Trang 404 (`not-found.tsx`)
- **`404.h1`**: `Không tìm thấy trang`
- **`404.desc`**: `Bài hướng dẫn có thể chưa được xuất bản hoặc đường dẫn đã thay đổi.`
- **`404.cta`**: `Quay về trang chủ`

---

## 9. 5 Trang tin cậy (Trust Pages)

### 9.1. Giới thiệu (`/gioi-thieu`)
*Nguồn: `web/src/app/gioi-thieu/page.tsx`*
- **Title**: `Giới thiệu & Quy trình kiểm chứng`
- **Meta description**: `Giới thiệu Hỏi Đúng Chỗ (hoidungcho.com), đội ngũ biên tập và quy trình đối chiếu nguồn chính thức trước khi xuất bản.`
- **Kicker**: `Về tòa soạn`
- **H1**: `Giới thiệu Hỏi Đúng Chỗ`
- **Đoạn 1**: `Hỏi Đúng Chỗ (hoidungcho.com) là chuyên trang hướng dẫn kỹ thuật về công cụ số. Chúng tôi hướng dẫn cách thiết lập và xử lý các lỗi người dùng Việt Nam thường gặp khi dùng email tên miền riêng, bán hàng quốc tế, tự động hoá và WordPress.`
- **Đoạn 2**: `Chúng tôi viết hướng dẫn dựa trên tài liệu gốc của nhà cung cấp (Google Workspace, Cloudflare, Payoneer, Etsy, WordPress, MariaDB…). Biên tập viên đối chiếu và kiểm chứng từng bài trước khi đăng.`
- **H2**: `Người viết và người duyệt`
- **Thành viên 1**: `Minh Hoàng — Biên tập kỹ thuật` — `Phụ trách kiểm tra cấu hình DNS, xác thực email, Google Apps Script và quản trị máy chủ WordPress/Linux.`
- **Thành viên 2**: `Lan Anh — Kiểm chứng nội dung và vận hành` — `Phụ trách kiểm tra liên kết đến tài liệu chính thức, rà soát phạm vi áp dụng và tiếp nhận phản hồi từ mục Thảo luận.`
- **Liên kết cuối**: `Xem chi tiết quy trình rà soát và duyệt bình luận tại Chính sách biên tập →`

### 9.2. Chính sách biên tập (`/chinh-sach-bien-tap`)
*Nguồn: `web/src/app/chinh-sach-bien-tap/page.tsx`*
- **Title**: `Chính sách biên tập và kiểm chứng`
- **Meta description**: `Cách Hỏi Đúng Chỗ đối chiếu tài liệu chính thức, rà soát bài viết, nêu phạm vi áp dụng và duyệt bình luận.`
- **Kicker**: `Chuẩn mực E-E-A-T`
- **H1**: `Chính sách biên tập và kiểm chứng`
- **Mục 1**: `Chúng tôi đối chiếu từng bước cấu hình với tài liệu gốc của nhà cung cấp và ghi ngày truy cập trong mục Nguồn tham khảo.`
- **Mục 2**: `Chúng tôi không tự động xuất bản hàng loạt. Trước khi đăng, mỗi bài đều có người viết và người duyệt rà soát theo 4 tiêu chí.`
- **Mục 3**: `Chúng tôi chỉ mô tả những thử nghiệm đã thực hiện. Mỗi bài đều có mục Phạm vi & Giới hạn và chỉ dùng ảnh chụp thật hoặc sơ đồ kỹ thuật chính xác.`
- **Mục 4**: `Chúng tôi không đăng nội dung YMYL về chẩn đoán y tế, tư vấn pháp lý, kê khai thuế, đầu tư tài chính cá nhân hoặc hồ sơ visa và nhập cư.`
- **Mục 5**: `Ở mục Thảo luận cuối mỗi bài, bạn có thể chọn Hỏi thêm hoặc Báo nội dung sai hoặc đã cũ. Chúng tôi duyệt bình luận trước khi hiển thị để lọc spam. Nếu phản hồi dẫn đến chỉnh sửa, chúng tôi đổi ngày cập nhật ở đầu bài và gắn nhãn Đã cập nhật vào bài cho bình luận đó.`

### 9.3. Công khai liên kết tiếp thị (`/cong-khai-tiep-thi`)
*Nguồn: `web/src/app/cong-khai-tiep-thi/page.tsx`*
- **Title**: `Công khai liên kết tiếp thị`
- **Meta description**: `Cách Hỏi Đúng Chỗ (hoidungcho.com) sử dụng liên kết tiếp thị (affiliate).`
- **Kicker**: `Minh bạch`
- **H1**: `Công khai liên kết tiếp thị`
- **Đoạn 1**: `Một số bài trên Hỏi Đúng Chỗ có thể dùng liên kết tiếp thị (affiliate) đến dịch vụ phần mềm, tên miền hoặc hosting được nhắc trong bài. Các liên kết này giúp duy trì việc biên tập, đối chiếu tài liệu và vận hành website miễn phí cho độc giả.`
- **Đoạn 2**: `Nếu bạn đăng ký dịch vụ qua liên kết đó, chúng tôi có thể nhận một khoản hoa hồng nhỏ. Bạn vẫn trả mức phí thông thường. Khoản hoa hồng không ảnh hưởng đến nội dung kiểm chứng kỹ thuật hay thứ tự khuyến nghị trong bài.`

### 9.4. Chính sách bảo mật (`/chinh-sach-bao-mat`)
*Nguồn: `web/src/app/chinh-sach-bao-mat/page.tsx`*
- **Title**: `Chính sách bảo mật`
- **Meta description**: `Cách Hỏi Đúng Chỗ (hoidungcho.com) giới hạn lượng dữ liệu thu thập và bảo vệ dữ liệu khi bạn bình luận hoặc liên hệ.`
- **Kicker**: `Quyền riêng tư`
- **H1**: `Chính sách bảo mật`
- **Đoạn 1**: `Hỏi Đúng Chỗ chỉ thu thập dữ liệu cá nhân cần thiết và không dùng tiện ích bình luận của bên thứ ba có chức năng theo dõi hoạt động đọc.`
- **Đoạn 2**: `Khi bạn bình luận hoặc báo lỗi trong mục Thảo luận, chúng tôi lưu tên hiển thị và nội dung để duyệt. Nếu bạn để lại email, chúng tôi chỉ dùng địa chỉ này để báo khi tòa soạn phản hồi, không hiển thị công khai hay chia sẻ với bên thứ ba.`

### 9.5. Liên hệ (`/lien-he`)
*Nguồn: `web/src/app/lien-he/page.tsx`*
- **Title**: `Liên hệ tòa soạn`
- **Meta description**: `Liên hệ ban biên tập Hỏi Đúng Chỗ (hoidungcho.com) để báo lỗi nội dung hoặc đề xuất câu hỏi mới.`
- **Kicker**: `Tòa soạn`
- **H1**: `Liên hệ`
- **Đoạn 1**: `Nếu một bước hướng dẫn đã cũ, liên kết đến tài liệu gốc đã đổi hoặc bạn có câu hỏi mới về công cụ số, cách nhanh nhất là gửi phản hồi ở mục Thảo luận cuối bài liên quan.`
- **Đoạn 2**: `Với các trao đổi khác, bạn có thể gửi email cho ban biên tập qua bientap@hoidungcho.com.`
