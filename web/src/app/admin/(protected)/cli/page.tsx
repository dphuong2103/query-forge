import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import CLIRunnerClient, {
  type CLIProviderView,
} from "@/components/CLIRunnerClient";

export const dynamic = "force-dynamic";

export default async function AdminCLIPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const res = await fetch(`${INTERNAL_API_URL}/api/admin/cli/providers`, {
    headers: { Cookie: cookieHeader },
    cache: "no-store",
  }).catch(() => null);

  const providers: CLIProviderView[] =
    res && res.ok
      ? (((await res.json()) as { providers?: CLIProviderView[] }).providers ||
        [])
      : [];

  return <CLIRunnerClient initialProviders={providers} />;
}
