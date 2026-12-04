-- +goose Up
-- +goose StatementBegin
UPDATE sites
SET umbrella_description = 'Công cụ số và hướng dẫn vận hành thực tế',
    updated_at = now()
WHERE slug = 'hoi-dung-cho';

UPDATE clusters
SET description = 'Thiết lập email tên miền riêng với Google Workspace, Microsoft 365 và cấu hình SPF/DKIM/DMARC.',
    updated_at = now()
WHERE slug = 'email-workspace';

UPDATE clusters
SET description = 'Hướng dẫn thiết lập và vận hành tài khoản bán hàng quốc tế với Etsy, Shopify và Payoneer.',
    updated_at = now()
WHERE slug = 'ban-hang-quoc-te';

UPDATE clusters
SET description = 'Quản trị WordPress và Nginx/MariaDB, cấu hình DNS trên Cloudflare, sao lưu và cải thiện tốc độ website.',
    updated_at = now()
WHERE slug = 'wordpress-hosting';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE sites
SET umbrella_description = 'Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ',
    updated_at = now()
WHERE slug = 'hoi-dung-cho';

UPDATE clusters
SET description = 'Cấu hình email tên miền riêng, Google Workspace, Microsoft 365, SPF/DKIM/DMARC.',
    updated_at = now()
WHERE slug = 'email-workspace';

UPDATE clusters
SET description = 'Quy trình kỹ thuật và vận hành công cụ cho Etsy, Shopify, Payoneer, tài khoản bán hàng xuyên biên giới.',
    updated_at = now()
WHERE slug = 'ban-hang-quoc-te';

UPDATE clusters
SET description = 'Quản trị WordPress, Nginx/MariaDB, DNS Cloudflare, backup và tối ưu tốc độ hosting.',
    updated_at = now()
WHERE slug = 'wordpress-hosting';
-- +goose StatementEnd
