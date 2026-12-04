BEGIN;

CREATE OR REPLACE FUNCTION pg_temp.upsert_demo_article(
  p_site_id UUID,
  p_admin_id UUID,
  p_cluster_id UUID,
  p_slug TEXT,
  p_title TEXT,
  p_meta_desc TEXT,
  p_direct_answer TEXT,
  p_scope TEXT,
  p_body TEXT,
  p_faq JSONB,
  p_refs JSONB,
  p_affiliate JSONB,
  p_tags TEXT[],
  p_published_at TIMESTAMPTZ
) RETURNS VOID LANGUAGE plpgsql AS $proc$
DECLARE
  v_topic_id UUID;
  v_rr_id UUID;
  v_art_id UUID;
BEGIN
  SELECT id INTO v_art_id FROM articles WHERE site_id = p_site_id AND slug = p_slug;
  IF v_art_id IS NOT NULL THEN
    UPDATE articles
    SET title = p_title,
        meta_title = p_title,
        meta_description = p_meta_desc,
        direct_answer = p_direct_answer,
        scope_limitations = p_scope,
        body_markdown = p_body,
        faq_json = p_faq,
        references_json = p_refs,
        affiliate_tools_json = p_affiliate,
        tags = p_tags,
        author_name = 'Minh Hoàng',
        status = 'published',
        published_at = p_published_at,
        updated_at = p_published_at
    WHERE id = v_art_id;
    RETURN;
  END IF;

  INSERT INTO topics (
    site_id, cluster_id, original_question, canonical_query_vi,
    normalized_query_key, search_intent, status, approved_by, approved_at
  ) VALUES (
    p_site_id, p_cluster_id, p_title, p_title,
    'demo-' || p_slug, 'how_to', 'approved', p_admin_id, p_published_at
  ) RETURNING id INTO v_topic_id;

  INSERT INTO research_reports (
    site_id, topic_id, status, summary, sources_json, claims_json
  ) VALUES (
    p_site_id, v_topic_id, 'completed', p_meta_desc, p_refs, '[]'::jsonb
  ) RETURNING id INTO v_rr_id;

  INSERT INTO articles (
    site_id, cluster_id, topic_id, research_report_id,
    slug, title, meta_title, meta_description, direct_answer,
    scope_limitations, body_markdown, faq_json, references_json,
    affiliate_tools_json, tags, author_name, status,
    human_checklist_json, reviewer_id, reviewed_at, published_at, updated_at
  ) VALUES (
    p_site_id, p_cluster_id, v_topic_id, v_rr_id,
    p_slug, p_title, p_title, p_meta_desc, p_direct_answer,
    p_scope, p_body, p_faq, p_refs,
    p_affiliate, p_tags, 'Minh Hoàng', 'published',
    '{"sources_verified":true,"no_fake_testing":true,"natural_vietnamese":true,"scope_verified":true}'::jsonb,
    p_admin_id, p_published_at, p_published_at, p_published_at
  );
END;
$proc$;

DO $$
DECLARE
  v_site_id UUID;
  v_admin_id UUID;
  v_c_email UUID;
  v_c_intl UUID;
  v_c_auto UUID;
  v_c_wp UUID;
  v_flagship_id UUID;
  v_comment_1_id UUID;
BEGIN
  SELECT id INTO v_site_id FROM sites WHERE slug = 'hoi-dung-cho' LIMIT 1;
  SELECT id INTO v_admin_id FROM admin_users WHERE email = 'admin@hoidungcho.com' LIMIT 1;
  SELECT id INTO v_c_email FROM clusters WHERE site_id = v_site_id AND slug = 'email-workspace';
  SELECT id INTO v_c_intl FROM clusters WHERE site_id = v_site_id AND slug = 'ban-hang-quoc-te';
  SELECT id INTO v_c_auto FROM clusters WHERE site_id = v_site_id AND slug = 'tu-dong-hoa';
  SELECT id INTO v_c_wp FROM clusters WHERE site_id = v_site_id AND slug = 'wordpress-hosting';

  -- Clean up earlier auto-generated handoff review drafts & rename flagship slug cleanly
  UPDATE articles
  SET title = 'Email gửi từ tên miền riêng bị vào Spam Gmail: cách cấu hình SPF, DKIM và DMARC đúng',
      meta_title = 'Email tên miền riêng vào Spam Gmail: cấu hình SPF, DKIM, DMARC đúng',
      meta_description = 'Hướng dẫn từng bước thiết lập 3 bản ghi xác thực email giúp thư gửi từ tên miền công ty vào thẳng hộp thư đến thay vì mục Thư rác.',
      direct_answer = 'Giữ duy nhất một bản ghi TXT SPF chứa include:_spf.google.com, tạo khóa DKIM 2048-bit trong Google Admin Console rồi thêm bản ghi google._domainkey vào DNS, và bật bản ghi _dmarc bắt đầu từ chính sách p=none trước khi nâng lên quarantine.',
      scope_limitations = 'Áp dụng cho tên miền riêng gửi thư qua Google Workspace quản trị DNS trên Cloudflare, Tenten, Mắt Bão hoặc P.A Việt Nam. Nếu bạn gửi thêm bản tin qua dịch vụ thứ ba (Mailchimp, Brevo, Amazon SES), cần gộp cơ chế include: vào cùng một bản ghi SPF duy nhất và kiểm tra giới hạn tối đa 10 lần tra cứu DNS theo RFC 7208.',
      author_name = 'Minh Hoàng',
      body_markdown = E'![Sơ đồ chuỗi xác thực email từ máy chủ gửi qua SPF, DKIM và DMARC đến hộp thư đến Gmail](/media/spf-dkim-dmarc-flow.webp "Sơ đồ 1: Chuỗi xác thực email trước khi vào hộp thư đến Gmail (bước DMARC quyết định chính sách xử lý).")\n\n## Kiểm tra bản ghi hiện tại\n\nTrước khi thêm mới, hãy kiểm tra tên miền đã có bản ghi SPF cũ (từ hosting cPanel hoặc dịch vụ email trước đây) hay chưa. Theo chuẩn RFC 7208, mỗi tên miền chỉ được phép tồn tại **một bản ghi TXT SPF duy nhất**; nếu có từ hai bản ghi bắt đầu bằng `v=spf1` trở lên, hệ thống nhận thư sẽ đánh dấu lỗi `PermError`.\n\n> Không xóa các bản ghi MX đang hoạt động. Chỉ chỉnh sửa bản ghi TXT chứa `v=spf1`, tuyệt đối không tạo thêm dòng SPF thứ hai.\n\n## Thêm bản ghi SPF trên trình quản lý DNS\n\nMở trình quản lý DNS của tên miền (ví dụ Cloudflare), chọn thêm bản ghi loại `TXT`, điền Name là `@` và dán giá trị sau:\n\n```dns\nv=spf1 include:_spf.google.com ~all\n```\n\n![Minh họa cách điền bản ghi TXT SPF trên trình quản lý DNS với 3 vùng cần kiểm tra: Type, Name và Content](/media/cloudflare-dns-spf-annotated.webp "Chú thích vùng nhập liệu bản ghi TXT SPF trên giao diện quản trị DNS, đối chiếu ngày 12/03/2026.")\n\nNếu tên miền đồng thời gửi thư từ một dịch vụ email marketing khác, hãy gộp thêm cụm `include:` của dịch vụ đó vào trước `~all` trong cùng dòng trên.\n\n## Bật khóa DKIM 2048-bit trong Google Admin Console\n\nTruy cập `Admin Console > Ứng dụng > Google Workspace > Gmail > Xác thực email`, chọn tên miền cần cấu hình và nhấn **Tạo bản ghi mới** (chọn độ dài khóa `2048-bit`, tiền tố mặc định `google`).\n\nSao chép tên máy chủ `google._domainkey` cùng chuỗi giá trị `v=DKIM1; k=rsa; p=...` dán vào một bản ghi `TXT` mới trên DNS (tắt proxy/đám mây cam nếu dùng Cloudflare). Đợi DNS lan truyền rồi quay lại Admin Console nhấn **Bắt đầu xác thực**.\n\n## Thiết lập bản ghi DMARC và theo dõi báo cáo\n\nTạo bản ghi `TXT` mới với Name là `_dmarc` và giá trị khởi đầu ở chế độ giám sát (`p=none`) để không làm gián đoạn thư hợp lệ:\n\n```dns\nv=DMARC1; p=none; rua=mailto:dmarc@tenmien.vn\n```\n\nSau khi hoàn tất cả ba bản ghi, gửi một thư thử nghiệm sang hộp thư Gmail cá nhân và mở mục **Hiển thị bản gốc** để xác nhận cả `SPF`, `DKIM` và `DMARC` đều báo `PASS`. Khi báo cáo ổn định sau 2–4 tuần, bạn có thể nâng dần chính sách lên `p=quarantine`.',
      faq_json = '[
        {"question":"Cấu hình xong mất bao lâu để email hết vào Spam Gmail?","answer":"Bản ghi DNS thường cập nhật sau 15 phút đến 48 giờ. Sau khi SPF, DKIM và DMARC cùng báo PASS trong tiêu đề thư, độ uy tín tên miền sẽ cải thiện dần qua các lần gửi thực tế."},
        {"question":"Dùng thêm Mailchimp hoặc Brevo thì sửa SPF như thế nào?","answer":"Gộp thêm cụm include: của dịch vụ đó vào cùng một bản ghi TXT SPF duy nhất trước ~all, không tạo dòng TXT v=spf1 thứ hai."},
        {"question":"Nên chọn p=none hay p=quarantine ngay từ đầu cho DMARC?","answer":"Nên bắt đầu với p=none trong 2–4 tuần để theo dõi báo cáo tổng hợp, chắc chắn không bỏ sót hệ thống gửi thư hợp lệ nào rồi mới nâng lên p=quarantine."}
      ]'::jsonb,
      references_json = '[
        {"title":"Google Workspace Admin Help — Ngăn chặn thư rác bằng bản ghi SPF","url":"https://support.google.com/a/answer/33786","accessed_at":"2026-03-12"},
        {"title":"Google Workspace Admin Help — Bật xác thực DKIM cho tên miền","url":"https://support.google.com/a/answer/174124","accessed_at":"2026-03-12"},
        {"title":"Google — Hướng dẫn dành cho người gửi email (Email sender guidelines)","url":"https://support.google.com/a/answer/81126","accessed_at":"2026-03-12"}
      ]'::jsonb,
      affiliate_tools_json = '[
        {"name":"Google Workspace","description":"Hệ thống email doanh nghiệp theo tên miền riêng hỗ trợ DKIM 2048-bit","url":"https://workspace.google.com/"},
        {"name":"Cloudflare DNS","description":"Quản lý bản ghi DNS tốc độ cao, miễn phí cập nhật TXT/MX","url":"https://www.cloudflare.com/dns/"}
      ]'::jsonb,
      tags = ARRAY['spf','dkim','dmarc','google-workspace'],
      published_at = '2026-12-03T08:00:00Z',
      updated_at = '2026-12-03T08:00:00Z'
  WHERE slug = 'email-ten-mien-rieng-vao-spam-gmail-cach-cau-hinh-spf-dkim-dmarc-chu-c41536'
  RETURNING id INTO v_flagship_id;

  -- Seed 3 realistic approved comments on the flagship article (idempotent check)
  IF v_flagship_id IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM article_comments WHERE article_id = v_flagship_id AND status = 'approved'
  ) THEN
    INSERT INTO article_comments (
      site_id, article_id, comment_type, is_editorial_reply, author_name, body, status, updated_article, created_at
    ) VALUES (
      v_site_id, v_flagship_id, 'question', false, 'Nguyễn Hoàng Nam',
      'Mình làm tới bước 3 trong Google Admin Console nhưng nút "Bắt đầu xác thực" báo lỗi chưa tìm thấy bản ghi TXT dù đã đợi hơn 2 tiếng trên Cloudflare.',
      'approved', false, '2026-12-03T10:15:00Z'
    ) RETURNING id INTO v_comment_1_id;

    INSERT INTO article_comments (
      site_id, article_id, parent_id, comment_type, is_editorial_reply, author_name, body, status, updated_article, created_at
    ) VALUES (
      v_site_id, v_flagship_id, v_comment_1_id, 'question', true, 'Hỏi Đúng Chỗ',
      'Bạn kiểm tra lại ô Name trên Cloudflare: chỉ điền google._domainkey (không lặp lại tên miền phía sau nếu hệ thống tự nối sẵn) và đảm bảo không dán kèm dấu ngoặc kép thừa quanh chuỗi v=DKIM1. Bạn có thể tra nhanh bằng lệnh dig TXT google._domainkey.tenmien.vn.',
      'approved', false, '2026-12-03T11:05:00Z'
    );

    INSERT INTO article_comments (
      site_id, article_id, comment_type, is_editorial_reply, author_name, body, status, updated_article, created_at
    ) VALUES (
      v_site_id, v_flagship_id, 'error_report', false, 'Trần Minh Thư',
      'Tên miền bên mình dùng thêm Brevo nên có sẵn một bản ghi v=spf1 rồi. Nhờ bài nhắc rõ chuẩn RFC 7208 không tạo dòng thứ hai nên mình gộp include: vào một dòng duy nhất và đã PASS ngay.',
      'approved', true, '2026-12-03T14:30:00Z'
    );

    INSERT INTO article_comments (
      site_id, article_id, comment_type, is_editorial_reply, author_name, body, status, updated_article, created_at
    ) VALUES (
      v_site_id, v_flagship_id, 'question', false, 'Phạm Quốc Bảo',
      'Cho mình hỏi sau khi đổi DMARC từ p=none sang p=quarantine thì mất bao lâu để Gmail ngừng gắn cảnh báo dấu chấm hỏi ở thư gửi ra?',
      'approved', false, '2026-12-04T02:20:00Z'
    );
  END IF;

  -- Email & Workspace (+3 articles -> total 4, stays < 5 for noindex hub rule)
  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_email,
    'chuyen-email-cpanel-sang-google-workspace-khong-mat-thu',
    'Chuyển email công ty từ hosting cPanel sang Google Workspace không mất thư cũ',
    'Quy trình di chuyển toàn bộ hộp thư IMAP từ cPanel sang Google Workspace trước khi đổi bản ghi MX để không gián đoạn nhận thư.',
    'Tạo sẵn toàn bộ tài khoản người dùng trên Google Workspace, dùng Data Migration (IMAP) để đồng bộ thư cũ từ máy chủ cPanel trước, sau đó mới đổi bản ghi MX và chạy đợt đồng bộ delta cuối cùng.',
    'Áp dụng cho hộp thư cPanel hỗ trợ IMAP over SSL (cổng 993) và gói Google Workspace Business Starter trở lên.',
    E'## Chuẩn bị tài khoản và mật khẩu ứng dụng IMAP\n\nTạo đủ địa chỉ email tương ứng trên Google Admin Console và ghi lại máy chủ IMAP của hosting cPanel (thường là `mail.tenmien.vn`, cổng `993`).\n\n## Chạy công cụ Data Migration trên Admin Console\n\nVào `Dữ liệu > Nhập và xuất dữ liệu > Di chuyển dữ liệu`, chọn nguồn `Other IMAP Server` và khởi chạy đồng bộ đợt 1 trước khi thay đổi DNS.\n\n## Đổi bản ghi MX và chạy đồng bộ bổ sung\n\nCập nhật bản ghi `MX` về `smtp.google.com` (mức ưu tiên `1`) theo hướng dẫn mới của Google Workspace, chờ 24 giờ rồi chạy bước đồng bộ phần thư phát sinh cuối cùng.',
    '[]'::jsonb,
    '[{"title":"Google Workspace Admin Help — Migrate email with the data migration service","url":"https://support.google.com/a/answer/6003169","accessed_at":"2026-03-10"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['google-workspace','cpanel','imap'],
    '2026-12-01T08:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_email,
    'sua-loi-550-5-7-26-unauthenticated-email-from-domain-gmail',
    'Sửa lỗi 550-5.7.26 Unauthenticated email from domain khi gửi tới Gmail',
    'Cách đọc mã lỗi 550-5.7.26 từ máy chủ Gmail và xử lý triệt để nguyên nhân thiếu xác thực SPF hoặc DKIM.',
    'Mã lỗi 550-5.7.26 xuất hiện khi tên miền gửi thư chưa có bản ghi SPF hoặc DKIM hợp lệ theo chính sách người gửi của Gmail. Bổ sung bản ghi TXT SPF khớp IP gửi và ký DKIM sẽ khắc phục ngay sau khi DNS cập nhật.',
    'Áp dụng cho lỗi trả về trực tiếp từ smtp.gmail.com đối với tên miền doanh nghiệp hoặc máy chủ SMTP riêng.',
    E'## Đọc chính xác nguyên nhân trong thư trả về (Bounce)\n\nKiểm tra dòng thông báo ngay sau mã `550-5.7.26` để xác định Gmail đang từ chối do thiếu `SPF`, thiếu `DKIM` hay do bản ghi `DMARC` đặt chính sách `p=reject`.\n\n## Khắc phục bản ghi SPF/DKIM tương ứng\n\nĐảm bảo địa chỉ IP hoặc máy chủ SMTP gửi thư được liệt kê trong `v=spf1` và chữ ký DKIM trùng khớp tên miền ở phần `From:`.',
    '[]'::jsonb,
    '[{"title":"Google — SMTP error reference (550-5.7.26)","url":"https://support.google.com/a/answer/3726730","accessed_at":"2026-03-09"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['gmail','smtp','spf'],
    '2026-11-28T08:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_email,
    'tao-bi-danh-email-alias-google-workspace-mien-phi',
    'Tạo bí danh email (Alias) cho nhân viên trong Google Workspace không tốn phí giấy phép',
    'Cách thêm tối đa 30 địa chỉ email phụ như info@, ketoan@ vào chung một hộp thư Google Workspace mà không cần mua thêm user.',
    'Vào Google Admin Console > Danh bạ > Người dùng > chọn tài khoản chính > Email thay thế để thêm địa chỉ phụ miễn phí, sau đó cấu hình "Gửi thư bằng địa chỉ" trong Gmail.',
    'Áp dụng cho mọi gói Google Workspace; mỗi tài khoản hỗ trợ tối đa 30 bí danh email.',
    E'## Thêm email thay thế trong Admin Console\n\nMở chi tiết người dùng trong `Admin Console`, chọn mục `Thông tin người dùng > Email thay thế` và nhập địa chỉ bí danh cần tạo.\n\n## Bật quyền gửi đi bằng địa chỉ bí danh trong Gmail\n\nMở `Cài đặt Gmail > Tài khoản > Gửi thư bằng địa chỉ` để có thể vừa nhận vừa trả lời bằng địa chỉ bí danh mới.',
    '[]'::jsonb,
    '[{"title":"Google Workspace Admin Help — Add or delete an alternate email address (email alias)","url":"https://support.google.com/a/answer/33327","accessed_at":"2026-03-08"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['google-workspace','alias'],
    '2026-11-24T08:00:00Z'
  );

  -- Bán hàng quốc tế (3 articles -> < 5)
  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_intl,
    'rut-tien-payoneer-ve-ngan-hang-viet-nam-bi-giu-lenh',
    'Rút tiền Payoneer về ngân hàng Việt Nam bị giữ lệnh: cần kiểm tra và chuẩn bị giấy tờ gì?',
    'Các nguyên nhân phổ biến khiến lệnh rút tiền Payoneer chuyển trạng thái Pending hoặc Under Review và hồ sơ xác minh cần nộp.',
    'Khi lệnh rút bị giữ, mở ngay Trung tâm xác minh (Verification Center) trong tài khoản Payoneer để kiểm tra yêu cầu bổ sung CCCD/hộ chiếu, sao kê địa chỉ hoặc hợp đồng/hóa đơn nguồn tiền từ sàn thương mại.',
    'Chỉ hướng dẫn quy trình kỹ thuật và đối chiếu tài liệu hỗ trợ chính thức của Payoneer, không thay thế tư vấn pháp lý hay thuế.',
    E'## Kiểm tra Trung tâm xác minh (Verification Center)\n\nĐăng nhập Payoneer, truy cập `Settings > Verification Center` để xem danh sách giấy tờ đang ở trạng thái `Action Required`.\n\n## Chuẩn hóa tên tài khoản ngân hàng thụ hưởng\n\nĐảm bảo tên chủ tài khoản ngân hàng Việt Nam viết không dấu khớp chính xác thứ tự với tên đăng ký Payoneer để tránh bị hoàn lệnh qua SWIFT/Local Bank Transfer.',
    '[]'::jsonb,
    '[{"title":"Payoneer Support — Verification Center & Document Requirements","url":"https://payoneer.custhelp.com/","accessed_at":"2026-03-11"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['payoneer','ban-hang-quoc-te'],
    '2026-12-02T09:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_intl,
    'tai-khoan-etsy-moi-mo-bi-tam-khoa-sau-khi-dang-san-pham',
    'Tài khoản Etsy mới mở bị tạm khóa (Suspended) sau khi đăng sản phẩm đầu tiên: quy trình kiểm tra',
    'Cách kiểm tra nguyên nhân khóa tự động trên shop Etsy mới và các thông tin bắt buộc khi gửi yêu cầu xem xét lại qua Etsy Appeal.',
    'Etsy thường tạm khóa tự động shop mới nếu thông tin định danh, thẻ thanh toán, IP đăng nhập hoặc mô tả sản phẩm kích hoạt bộ lọc an toàn. Kiểm tra email từ Etsy, xác minh lại Identity Verification rồi gửi kháng nghị duy nhất qua Appeal Center.',
    'Áp dụng cho quy trình hỗ trợ chính thức của Etsy Seller Handbook; kết quả mở khóa phụ thuộc hoàn toàn vào xét duyệt của Etsy.',
    E'## Kiểm tra hộp thư và thông báo trong Shop Manager\n\nTìm email từ địa chỉ chính thức của Etsy để biết tài khoản bị tạm giữ xác minh danh tính hay vi phạm chính sách sản phẩm thủ công.\n\n## Gửi đơn xem xét lại qua Appeal Center\n\nChuẩn bị ảnh chụp rõ nguồn gốc sản phẩm, quy trình sản xuất hoặc đối tác sản xuất (Production Partner) và gửi một yêu cầu rõ ràng duy nhất.',
    '[]'::jsonb,
    '[{"title":"Etsy Help Center — Why Was My Account Suspended?","url":"https://help.etsy.com/hc/en-us/articles/115015672628","accessed_at":"2026-03-11"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['etsy','ban-hang-quoc-te'],
    '2026-11-29T09:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_intl,
    'ket-noi-ten-mien-rieng-cloudflare-vao-shopify-chuan-ssl',
    'Kết nối tên miền Cloudflare vào Shopify không bị lỗi SSL Pending',
    'Thiết lập bản ghi A và CNAME đúng chuẩn DNS-only trên Cloudflare để Shopify tự động cấp chứng chỉ TLS trong vài phút.',
    'Tắt đám mây cam (chuyển sang DNS only) trên Cloudflare, trỏ bản ghi A của tên miền gốc về 23.227.38.65 và bản ghi CNAME www về shops.myshopify.com.',
    'Áp dụng cho tên miền quản lý DNS tại Cloudflare kết nối vào các gói Shopify tiêu chuẩn.',
    E'## Cập nhật bản ghi A và CNAME về chế độ DNS only\n\nShopify đã tích hợp sẵn hạ tầng Cloudflare O2O, vì vậy cần đặt Proxy status là `DNS only` cho cả bản ghi `@` và `www` khi xác minh ban đầu.\n\n## Xác minh kết nối trong Shopify Admin\n\nVào `Settings > Domains > Connect existing domain` và nhấn `Verify connection` để kích hoạt chứng chỉ TLS tự động.',
    '[]'::jsonb,
    '[{"title":"Shopify Help Center — Connecting a third-party domain manually","url":"https://help.shopify.com/en/manual/domains/add-a-domain/connecting-domains/connect-domain-manual","accessed_at":"2026-03-07"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['shopify','cloudflare','dns'],
    '2026-11-22T09:00:00Z'
  );

  -- Tự động hoá (3 articles -> < 5)
  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_auto,
    'tu-dong-gui-email-bao-cao-pdf-tu-google-sheets-bang-apps-script',
    'Tự động gửi email báo cáo PDF từ Google Sheets mỗi sáng bằng Apps Script',
    'Viết hàm Google Apps Script xuất một sheet cụ thể sang PDF khổ ngang và đặt lịch Time-driven Trigger gửi tự động mỗi sáng.',
    'Dùng UrlFetchApp gọi đường dẫn export PDF của Google Sheets kèm OAuth token của ScriptApp, sau đó đính kèm tệp blob vào MailApp.sendEmail và gắn Time-driven Trigger chạy hàng ngày.',
    'Áp dụng cho tài khoản Gmail miễn phí (giới hạn 100 email/ngày) và Google Workspace (1.500 email/ngày) theo hạn mức Apps Script hiện hành.',
    E'## Tạo hàm xuất sheet thành tệp PDF\n\nMở `Tiện ích mở rộng > Apps Script` trong bảng tính và dán đoạn mã xuất sheet theo `gid`:\n\n```javascript\nfunction sendDailyPdfReport() {\n  const ss = SpreadsheetApp.getActiveSpreadsheet();\n  const sheet = ss.getSheetByName("BaoCao");\n  const url = `https://docs.google.com/spreadsheets/d/${ss.getId()}/export?format=pdf&gid=${sheet.getSheetId()}&portrait=false&fitw=true`;\n  const res = UrlFetchApp.fetch(url, {\n    headers: { Authorization: "Bearer " + ScriptApp.getOAuthToken() }\n  });\n  MailApp.sendEmail("quanly@tenmien.vn", "Báo cáo doanh thu hàng ngày", "Đính kèm báo cáo PDF tự động.", {\n    attachments: [res.getBlob().setName("bao-cao-ngay.pdf")]\n  });\n}\n```\n\n## Đặt lịch chạy tự động (Trigger)\n\nTrong thanh bên trái Apps Script, chọn `Trình kích hoạt > Thêm trình kích hoạt`, chọn nguồn sự kiện `Theo thời gian` và khung giờ gửi sáng mong muốn.',
    '[]'::jsonb,
    '[{"title":"Google Developers — Apps Script Quotas and MailApp Reference","url":"https://developers.google.com/apps-script/guides/services/quotas","accessed_at":"2026-03-10"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['apps-script','google-sheets'],
    '2026-12-02T07:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_auto,
    'sua-loi-exceeded-maximum-execution-time-google-apps-script',
    'Sửa lỗi "Exceeded maximum execution time" khi Apps Script xử lý 5.000 dòng Google Sheets',
    'Cách thay thao tác đọc/ghi từng ô bằng getValues()/setValues() theo mảng để giảm thời gian chạy từ hơn 6 phút xuống dưới 10 giây.',
    'Lỗi xảy ra khi hàm vượt giới hạn 6 phút của Google Apps Script do gọi getRange().getValue() trong vòng lặp. Đọc toàn bộ vùng dữ liệu một lần bằng getValues(), xử lý trong bộ nhớ JavaScript rồi ghi lại một lần bằng setValues().',
    'Áp dụng cho Google Apps Script (hạn mức 6 phút/lần chạy trên cả tài khoản cá nhân và Workspace).',
    E'## Loại bỏ lời gọi getRange trong vòng lặp\n\nMỗi lần gọi `getValue()` hoặc `setValue()` là một lời gọi dịch vụ mạng; lặp 5.000 lần sẽ chạm trần 6 phút.\n\n## Xử lý hàng loạt bằng mảng 2 chiều\n\nĐọc toàn bộ bảng bằng `sheet.getDataRange().getValues()`, biến đổi mảng trong bộ nhớ rồi ghi một lần duy nhất bằng `range.setValues(output)`.',
    '[]'::jsonb,
    '[{"title":"Google Developers — Apps Script Best Practices (Batch Operations)","url":"https://developers.google.com/apps-script/guides/support/best-practices","accessed_at":"2026-03-09"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['apps-script','google-sheets'],
    '2026-11-27T07:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_auto,
    'dong-bo-phan-hoi-google-forms-sang-slack-webhook',
    'Đồng bộ phản hồi Google Forms sang kênh Slack theo thời gian thực không cần công cụ trả phí',
    'Thiết lập Incoming Webhook của Slack và trình kích hoạt On Form Submit trong Apps Script để đẩy đơn hàng mới về Slack ngay lập tức.',
    'Tạo Incoming Webhook trong ứng dụng Slack nội bộ, sau đó gắn trigger On Form Submit trên Google Forms gọi UrlFetchApp.fetch gửi payload JSON sang đường dẫn webhook.',
    'Yêu cầu quyền tạo App/Incoming Webhook trong workspace Slack.',
    E'## Tạo Slack Incoming Webhook\n\nVào `api.slack.com/apps`, tạo ứng dụng mới, bật `Incoming Webhooks` và chọn kênh nhận thông báo.\n\n## Gắn hàm Apps Script với sự kiện On Form Submit\n\nLấy dữ liệu phản hồi từ `e.namedValues` và gửi yêu cầu `POST` dạng `application/json` tới webhook URL.',
    '[]'::jsonb,
    '[{"title":"Slack API Docs — Sending messages using Incoming Webhooks","url":"https://api.slack.com/messaging/webhooks","accessed_at":"2026-03-06"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['apps-script','slack','google-forms'],
    '2026-11-20T07:00:00Z'
  );

  -- WordPress & Hosting (3 articles -> < 5)
  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_wp,
    'sua-loi-error-establishing-a-database-connection-wordpress-mariadb',
    'Sửa lỗi "Error establishing a database connection" trên WordPress dùng Nginx và MariaDB',
    'Thứ tự kiểm tra dịch vụ MariaDB, thông tin wp-config.php và giới hạn RAM để khôi phục website WordPress bị mất kết nối cơ sở dữ liệu.',
    'Kiểm tra trạng thái dịch vụ MariaDB trước bằng systemctl status mariadb (thường bị OOM-killer dừng khi thiếu RAM), sau đó đối chiếu lại DB_NAME, DB_USER, DB_PASSWORD và DB_HOST trong wp-config.php.',
    'Áp dụng cho VPS Linux tự quản trị (Ubuntu/Debian) chạy WordPress với Nginx, PHP-FPM và MariaDB/MySQL.',
    E'## Kiểm tra dịch vụ MariaDB có đang chạy hay bị hết RAM\n\nĐăng nhập SSH và kiểm tra trạng thái cùng nhật ký bộ nhớ:\n\n```bash\nsystemctl status mariadb\ndmesg -T | grep -i oom\n```\n\nNếu dịch vụ bị dừng do thiếu bộ nhớ, khởi động lại MariaDB và bổ sung swap hoặc tối ưu `innodb_buffer_pool_size`.\n\n## Đối chiếu thông tin kết nối trong wp-config.php\n\nKiểm tra lại bốn hằng số `DB_NAME`, `DB_USER`, `DB_PASSWORD`, `DB_HOST` và thử đăng nhập trực tiếp bằng CLI `mysql -u user -p dbname`.',
    '[]'::jsonb,
    '[{"title":"WordPress Developer Resources — Debugging and wp-config.php","url":"https://developer.wordpress.org/advanced-administration/wordpress/wp-config/","accessed_at":"2026-03-11"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['wordpress','mariadb','nginx'],
    '2026-12-01T15:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_wp,
    'khac-phuc-loi-err-too-many-redirects-wordpress-cloudflare',
    'Khắc phục lỗi chuyển hướng vòng lặp (ERR_TOO_MANY_REDIRECTS) giữa WordPress và Cloudflare',
    'Tại sao chế độ SSL Flexible trên Cloudflare gây vòng lặp chuyển hướng với WordPress HTTPS và cách chuyển sang Full (strict) an toàn.',
    'Nguyên nhân phổ biến nhất là Cloudflare đang đặt SSL/TLS ở chế độ Flexible trong khi máy chủ gốc đã bật ép chuyển hướng sang HTTPS. Đổi chế độ SSL trên Cloudflare sang Full (strict) với chứng chỉ hợp lệ trên origin sẽ hết vòng lặp ngay.',
    'Áp dụng cho website WordPress chạy sau proxy Cloudflare đã cài Let''s Encrypt hoặc Cloudflare Origin Certificate trên máy chủ gốc.',
    E'## Kiểm tra chế độ SSL/TLS trên Cloudflare\n\nTruy cập bảng điều khiển Cloudflare `SSL/TLS > Overview`. Nếu đang là `Flexible`, Cloudflare gọi về máy chủ gốc qua HTTP cổng 80 khiến WordPress liên tục chuyển hướng 301 sang HTTPS.\n\n## Chuyển sang Full (strict) và kiểm tra Site URL\n\nCài chứng chỉ hợp lệ trên máy chủ gốc, chọn `Full (strict)` trên Cloudflare và xác nhận `WP_HOME` cùng `WP_SITEURL` dùng cùng một giao thức `https://`.',
    '[]'::jsonb,
    '[{"title":"Cloudflare Docs — ERR_TOO_MANY_REDIRECTS troubleshooting","url":"https://developers.cloudflare.com/ssl/troubleshooting/too-many-redirects/","accessed_at":"2026-03-08"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['wordpress','cloudflare','ssl'],
    '2026-11-26T15:00:00Z'
  );

  PERFORM pg_temp.upsert_demo_article(
    v_site_id, v_admin_id,
    v_c_wp,
    'tang-gioi-han-tai-tep-va-bo-nho-php-wordpress-vps-ubuntu',
    'Tăng giới hạn tải tệp và bộ nhớ PHP cho WordPress trên VPS Ubuntu dùng Nginx',
    'Đồng bộ 3 thông số upload_max_filesize, post_max_size trong php.ini và client_max_body_size trong Nginx để không bị lỗi 413.',
    'Muốn tải tệp lớn hơn 2MB lên WordPress chạy Nginx + PHP-FPM, phải chỉnh đồng thời upload_max_filesize và post_max_size trong php.ini, thêm client_max_body_size trong cấu hình Nginx rồi reload cả hai dịch vụ.',
    'Áp dụng cho VPS Ubuntu chạy Nginx và PHP-FPM 8.1/8.2/8.3.',
    E'## Cập nhật php.ini của PHP-FPM\n\nChỉnh sửa `/etc/php/8.2/fpm/php.ini` với các giá trị phù hợp như `upload_max_filesize = 64M`, `post_max_size = 64M`, `memory_limit = 256M`.\n\n## Thêm client_max_body_size vào Nginx\n\nThêm `client_max_body_size 64M;` trong khối `http` hoặc `server`, kiểm tra bằng `nginx -t` rồi tải lại cấu hình Nginx và PHP-FPM.',
    '[]'::jsonb,
    '[{"title":"NGINX Documentation — client_max_body_size directive","url":"https://nginx.org/en/docs/http/ngx_http_core_module.html#client_max_body_size","accessed_at":"2026-03-05"}]'::jsonb,
    '[]'::jsonb,
    ARRAY['wordpress','nginx','php'],
    '2026-11-18T15:00:00Z'
  );

  -- Recount published articles on all clusters
  UPDATE clusters c
  SET published_article_count = (
    SELECT COUNT(*)::integer FROM articles a WHERE a.cluster_id = c.id AND a.status = 'published'
  ),
  updated_at = now()
  WHERE c.site_id = v_site_id;
END $$;

COMMIT;
