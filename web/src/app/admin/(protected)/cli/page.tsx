import { cookies } from "next/headers";
import { INTERNAL_API_URL } from "@/lib/api";
import CLIRunnerClient, {
  type CLIProviderView,
  type CLISettingsView,
  type InstalledSkillView,
  type LoopConfigView,
} from "@/components/CLIRunnerClient";

export const dynamic = "force-dynamic";

export default async function AdminCLIPage() {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");

  const headers = { Cookie: cookieHeader };
  const [res, loopRes] = await Promise.all([
    fetch(`${INTERNAL_API_URL}/api/admin/cli/providers`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
    fetch(`${INTERNAL_API_URL}/api/admin/cli/loop-config`, {
      headers,
      cache: "no-store",
    }).catch(() => null),
  ]);

  const payload =
    res && res.ok
      ? ((await res.json()) as {
          providers?: CLIProviderView[];
          settings?: CLISettingsView;
          installed_skills?: InstalledSkillView[];
        })
      : {};

  const loopPayload =
    loopRes && loopRes.ok
      ? ((await loopRes.json()) as {
          config?: LoopConfigView;
          defaults?: LoopConfigView;
        })
      : {};

  return (
    <CLIRunnerClient
      initialProviders={payload.providers || []}
      initialSettings={
        payload.settings || { auto_run_cli: true, default_cli_provider: "" }
      }
      initialSkills={payload.installed_skills || []}
      initialLoopConfig={loopPayload.config}
      defaultLoopConfig={loopPayload.defaults}
    />
  );
}
