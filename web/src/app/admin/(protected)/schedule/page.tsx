import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import ScheduleClient, { type SchedulePayload } from "@/components/ScheduleClient";

export const dynamic = "force-dynamic";

export default async function AdminSchedulePage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const res = await fetch(`${INTERNAL_API_URL}/api/admin/schedule`, {
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  }).catch(() => null);

  const payload: SchedulePayload =
    res && res.ok
      ? ((await res.json()) as SchedulePayload)
      : { items: [], today_published: 0, daily_publish_cap: 5, auto_publish: false };

  return <ScheduleClient initial={payload} />;
}
