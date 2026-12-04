import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import CLIRunnerClient, {
  type CLIProviderView,
  type CLISettingsView,
  type InstalledSkillView,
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

  const payload =
    res && res.ok
      ? ((await res.json()) as {
          providers?: CLIProviderView[];
          settings?: CLISettingsView;
          installed_skills?: InstalledSkillView[];
        })
      : {};

  return (
    <CLIRunnerClient
      initialProviders={payload.providers || []}
      initialSettings={
        payload.settings || { auto_run_cli: true, default_cli_provider: "" }
      }
      initialSkills={payload.installed_skills || []}
    />
  );
}
