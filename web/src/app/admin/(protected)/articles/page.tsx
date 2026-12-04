import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import ArticlesClient, {
  type ArticleRow,
  type ErrorReportRow,
} from "@/components/ArticlesClient";

export const dynamic = "force-dynamic";

export default async function AdminArticlesPage({
  searchParams,
}: {
  searchParams: Promise<{ article?: string }>;
}) {
  const sp = await searchParams;
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [articlesRes, reportsRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/articles`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/error-reports`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const articles: ArticleRow[] =
    articlesRes && articlesRes.ok
      ? (((await articlesRes.json()) as { articles: ArticleRow[] }).articles ||
        [])
      : [];

  const reports: ErrorReportRow[] =
    reportsRes && reportsRes.ok
      ? (((await reportsRes.json()) as { reports: ErrorReportRow[] }).reports ||
        [])
      : [];

  return (
    <ArticlesClient
      initialArticles={articles}
      initialReports={reports}
      initialSelectedId={sp.article || null}
    />
  );
}
