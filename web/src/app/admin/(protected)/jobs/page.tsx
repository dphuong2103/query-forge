import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import JobsClient, { type JobRow } from "@/components/JobsClient";

export const dynamic = "force-dynamic";

export default async function AdminJobsPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const res = await fetch(`${INTERNAL_API_URL}/api/admin/ops/jobs`, {
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  }).catch(() => null);

  const jobs: JobRow[] =
    res && res.ok
      ? (((await res.json()) as { jobs: JobRow[] }).jobs || [])
      : [];

  return <JobsClient initialJobs={jobs} />;
}
