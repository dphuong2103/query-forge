export const INTERNAL_API_URL =
  process.env.INTERNAL_API_URL || "http://127.0.0.1:8080";

export interface PublicHubItem {
  slug: string;
  name: string;
  description?: string;
  published_article_count: number;
  is_indexable?: boolean;
}

export interface PublicSiteNav {
  site: {
    slug: string;
    name: string;
    domain?: string;
    language: string;
    umbrella_description: string;
    hub_min_published_articles: number;
  };
  hubs: PublicHubItem[];
  categories: PublicHubItem[];
}

export interface SiteWithSettings {
  id: string;
  slug: string;
  name: string;
  domain: string;
  language: string;
  country_code: string;
  umbrella_description: string;
  is_active: boolean;
  auto_publish: boolean;
  daily_publish_cap: number;
  target_daily_cadence_min: number;
  target_daily_cadence_max: number;
  hub_min_published_articles: number;
  daily_ai_budget_usd: number;
  daily_serp_budget_usd: number;
  per_job_ai_budget_usd: number;
  llm_step_modes_json?: Record<string, "handoff" | "api">;
}

export interface ClusterRecord {
  id: string;
  site_id: string;
  slug: string;
  name: string;
  description: string;
  status: "active" | "scale" | "watch" | "killed";
  incumbent_domains: string[];
  min_published_articles: number;
  published_article_count: number;
}

export interface AdminUser {
  id: string;
  email: string;
  display_name: string;
  role: string;
  expires_at: string;
}

export const CANONICAL_CATEGORIES: PublicHubItem[] = [
  {
    slug: "email-workspace",
    name: "Email & Workspace",
    description:
      "Cấu hình DNS xác thực thư, chuyển đổi hộp thư doanh nghiệp và xử lý lỗi gửi nhận.",
    published_article_count: 0,
    is_indexable: false,
  },
  {
    slug: "ban-hang-quoc-te",
    name: "Bán hàng quốc tế",
    description:
      "Thủ tục xác minh tài khoản, giải quyết giữ lệnh thanh toán và vận hành sàn xuyên biên giới.",
    published_article_count: 0,
    is_indexable: false,
  },
  {
    slug: "tu-dong-hoa",
    name: "Tự động hoá",
    description:
      "Kịch bản Apps Script, tối ưu Google Sheets và tự động hoá quy trình làm việc nội bộ.",
    published_article_count: 0,
    is_indexable: false,
  },
  {
    slug: "wordpress-hosting",
    name: "WordPress & Hosting",
    description:
      "Khắc phục sự cố cơ sở dữ liệu, cấu hình Nginx/SSL Cloudflare và bảo trì máy chủ web.",
    published_article_count: 0,
    is_indexable: false,
  },
];

export async function fetchPublicSiteNav(): Promise<PublicSiteNav> {
  try {
    const res = await fetch(`${INTERNAL_API_URL}/api/public/site-nav`, {
      cache: "no-store",
    });
    if (res.ok) {
      const parsed = (await res.json()) as PublicSiteNav;
      return {
        ...parsed,
        categories:
          parsed.categories && parsed.categories.length > 0
            ? parsed.categories
            : CANONICAL_CATEGORIES,
      };
    }
  } catch {
    // Fall back gracefully when backend is unreachable during build.
  }
  return {
    site: {
      slug: "hoi-dung-cho",
      name: "Hỏi Đúng Chỗ",
      domain: "hoidungcho.com",
      language: "vi",
      umbrella_description:
        "Công cụ số cho người kinh doanh online và doanh nghiệp nhỏ",
      hub_min_published_articles: 5,
    },
    hubs: [],
    categories: CANONICAL_CATEGORIES,
  };
}
