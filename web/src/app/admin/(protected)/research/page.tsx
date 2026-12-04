import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import ResearchClient, { type ResearchReportRow } from "@/components/ResearchClient";

export const dynamic = "force-dynamic";

export default async function AdminResearchPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const res = await fetch(`${INTERNAL_API_URL}/api/admin/research`, {
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  }).catch(() => null);

  const reports: ResearchReportRow[] =
    res && res.ok
      ? (((await res.json()) as { reports: ResearchReportRow[] }).reports || [])
      : [];

  return <ResearchClient initialReports={reports} />;
}
