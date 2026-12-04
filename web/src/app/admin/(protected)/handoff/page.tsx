import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import HandoffClient, {
  type HandoffArticleOption,
  type HandoffJobRow,
  type HandoffTopicOption,
} from "@/components/HandoffClient";
import type { CLIProviderView } from "@/components/CLIRunnerClient";

export const dynamic = "force-dynamic";

export default async function AdminHandoffPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [jobsRes, topicsRes, articlesRes, cliRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/handoff/jobs`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/topics`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/articles`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/cli/providers`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const cliProviders: CLIProviderView[] =
    cliRes && cliRes.ok
      ? (((await cliRes.json()) as { providers?: CLIProviderView[] })
          .providers || [])
      : [];

  const jobsPayload =
    jobsRes && jobsRes.ok
      ? ((await jobsRes.json()) as {
          jobs?: HandoffJobRow[];
          pending_by_step?: Record<string, number>;
          step_modes?: Record<string, "handoff" | "api">;
          configured_api_providers?: Record<string, boolean>;
        })
      : {};

  const rawTopics =
    topicsRes && topicsRes.ok
      ? (
          (await topicsRes.json()) as {
            topics?: Array<{
              id: string;
              canonical_query_vi: string;
              original_question: string;
              cluster_name: string;
              status: string;
            }>;
          }
        ).topics || []
      : [];

  const topics: HandoffTopicOption[] = rawTopics.map((t) => ({
    id: t.id,
    label: t.canonical_query_vi || t.original_question,
    cluster_name: t.cluster_name,
    status: t.status,
  }));

  const rawArticles =
    articlesRes && articlesRes.ok
      ? (
          (await articlesRes.json()) as {
            articles?: Array<{
              id: string;
              title: string;
              cluster_name: string;
              status: string;
            }>;
          }
        ).articles || []
      : [];

  const articles: HandoffArticleOption[] = rawArticles.map((a) => ({
    id: a.id,
    title: a.title,
    cluster_name: a.cluster_name,
    status: a.status,
  }));

  return (
    <HandoffClient
      initialJobs={jobsPayload.jobs || []}
      initialPendingByStep={jobsPayload.pending_by_step || {}}
      initialStepModes={
        jobsPayload.step_modes || {
          query_mapping: "handoff",
          scoring_classifiers: "handoff",
          research: "handoff",
          draft: "handoff",
          qa: "handoff",
        }
      }
      topics={topics}
      articles={articles}
      cliProviders={cliProviders}
    />
  );
}
