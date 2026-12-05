import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import AdminOverviewClient, {
  type AutomationDashboardPayload,
} from "@/components/AdminOverviewClient";

export const dynamic = "force-dynamic";

export default async function AdminHomePage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const [readyRes, dashRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/readyz`, { cache: "no-store" }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/automation/dashboard`, {
      headers: { Cookie: cookieHeader },
      cache: "no-store",
    }).catch(() => null),
  ]);

  const backendHealthy = Boolean(readyRes && readyRes.ok);
  const initialDashboard =
    dashRes && dashRes.ok
      ? ((await dashRes.json()) as AutomationDashboardPayload)
      : null;

  return (
    <AdminOverviewClient
      backendHealthy={backendHealthy}
      initialDashboard={initialDashboard}
    />
  );
}
