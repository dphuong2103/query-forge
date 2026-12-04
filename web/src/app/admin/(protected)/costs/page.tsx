import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import PromptsManagerClient, {
  type PromptVersionRow,
} from "@/components/PromptsManagerClient";

export const dynamic = "force-dynamic";

interface CostsPayload {
  summary: {
    today_ai_usd: number;
    today_serp_usd: number;
    total_usd: number;
    total_tokens_in: number;
    total_tokens_out: number;
  };
  budgets: {
    daily_ai_budget_usd: number;
    daily_serp_budget_usd: number;
    per_job_ai_budget_usd: number;
  };
  logs: Array<{
    id: string;
    category: string;
    provider: string;
    operation: string;
    cost_usd: number;
    tokens_in: number;
    tokens_out: number;
    created_at: string;
  }>;
  prompts: PromptVersionRow[];
}

export default async function AdminCostsPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [res, handoffRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/ops/costs`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/handoff/jobs`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const handoffMeta =
    handoffRes && handoffRes.ok
      ? ((await handoffRes.json()) as {
          site_id?: string;
          step_modes?: Record<string, "handoff" | "api">;
          configured_api_providers?: Record<string, boolean>;
        })
      : {};

  const data: CostsPayload =
    res && res.ok
      ? ((await res.json()) as CostsPayload)
      : {
          summary: {
            today_ai_usd: 0,
            today_serp_usd: 0,
            total_usd: 0,
            total_tokens_in: 0,
            total_tokens_out: 0,
          },
          budgets: {
            daily_ai_budget_usd: 5,
            daily_serp_budget_usd: 2,
            per_job_ai_budget_usd: 1,
          },
          logs: [],
          prompts: [],
        };

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between">
        <h1 className="font-headline text-xl font-semibold">AI, Prompt &amp; Chi phí</h1>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg">
        <section className="grid grid-cols-1 md:grid-cols-4 gap-gutter-md">
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Chi phí AI hôm nay</div>
            <div className="font-code text-lg font-semibold mt-1">
              ${data.summary.today_ai_usd.toFixed(4)} / ${data.budgets.daily_ai_budget_usd.toFixed(2)}
            </div>
          </div>
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Chi phí SERP hôm nay</div>
            <div className="font-code text-lg font-semibold mt-1">
              ${data.summary.today_serp_usd.toFixed(4)} / ${data.budgets.daily_serp_budget_usd.toFixed(2)}
            </div>
          </div>
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Tổng chi phí tích lũy</div>
            <div className="font-code text-lg font-semibold mt-1">
              ${data.summary.total_usd.toFixed(4)}
            </div>
          </div>
          <div className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md">
            <div className="text-xs text-light-admin-on-surface-variant">Tổng token (In / Out)</div>
            <div className="font-code text-lg font-semibold mt-1">
              {data.summary.total_tokens_in.toLocaleString()} /{" "}
              {data.summary.total_tokens_out.toLocaleString()}
            </div>
          </div>
        </section>

        <PromptsManagerClient
          initialPrompts={data.prompts}
          siteId={handoffMeta.site_id || ""}
          initialStepModes={
            handoffMeta.step_modes || {
              query_mapping: "handoff",
              scoring_classifiers: "handoff",
              research: "handoff",
              draft: "handoff",
              qa: "handoff",
            }
          }
          configuredApiProviders={
            handoffMeta.configured_api_providers || {
              openai: false,
              anthropic: false,
              gemini: false,
            }
          }
        />

        <section className="bg-light-surface-card border border-light-admin-border rounded-lg overflow-hidden">
          <div className="px-4 py-2.5 bg-light-admin-surface border-b border-light-admin-border text-xs font-semibold">
            Nhật ký sử dụng API gần nhất ({data.logs.length})
          </div>
          <table className="w-full text-left border-collapse text-xs font-code">
            <thead className="bg-light-admin-surface border-b border-light-admin-border font-sans text-light-admin-on-surface-variant">
              <tr>
                <th className="px-4 py-2">Loại</th>
                <th className="px-3 py-2">Nhà cung cấp</th>
                <th className="px-3 py-2">Tác vụ</th>
                <th className="px-3 py-2 text-right">Tokens (In/Out)</th>
                <th className="px-3 py-2 text-right">Chi phí (USD)</th>
                <th className="px-4 py-2 text-right">Thời gian</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-light-admin-border">
              {data.logs.map((l) => (
                <tr key={l.id}>
                  <td className="px-4 py-2">{l.category}</td>
                  <td className="px-3 py-2">{l.provider}</td>
                  <td className="px-3 py-2">{l.operation}</td>
                  <td className="px-3 py-2 text-right">
                    {l.tokens_in}/{l.tokens_out}
                  </td>
                  <td className="px-3 py-2 text-right">${l.cost_usd.toFixed(4)}</td>
                  <td className="px-4 py-2 text-right">
                    {new Date(l.created_at).toLocaleString("vi-VN")}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </main>
    </>
  );
}
