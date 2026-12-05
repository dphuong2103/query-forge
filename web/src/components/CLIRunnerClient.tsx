"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import Link from "next/link";

export interface CLIProviderView {
  id: string;
  display_name: string;
  transport?: string;
  api_base_url?: string;
  binary_name: string;
  install_hint: string;
  is_builtin: boolean;
  enabled: boolean;
  default_model: string;
  model_flag: string;
  exec_args: string[];
  login_args: string[];
  stdin_prompt: boolean;
  output_mode: "stdout" | "file" | "json_field";
  output_json_field: string;
  auth_file_rel_path: string;
  token_env_keys: string[];
  auth_hint: string;
  notes: string;
  saved_env_keys?: string[];
  installed: boolean;
  binary_path?: string;
  version?: string;
  authenticated: boolean;
  auth_source?: string;
  supports_pty_auth: boolean;
  available_models?: string[];
}

export interface CLISettingsView {
  auto_run_cli: boolean;
  default_cli_provider: string;
}

export interface InstalledSkillView {
  name: string;
  description: string;
  targets: string[];
}

export interface LoopConfigView {
  auto_approve_topic: boolean;
  run_research: boolean;
  run_draft: boolean;
  run_qa: boolean;
  auto_revise_on_qa_fail: boolean;
  max_qa_auto_revisions: number;
  allow_web_search_on_revision: boolean;
  stage_timeout_minutes: number;
  max_concurrent_runs: number;
  qa_provider_id: string;
  qa_model: string;
  enforce_cross_vendor_qa: boolean;
  auto_publish_noindex: boolean;
  research_prompt: string;
  draft_prompt: string;
  qa_prompt: string;
  revision_prompt: string;
}

const FALLBACK_LOOP_CONFIG: LoopConfigView = {
  auto_approve_topic: true,
  run_research: true,
  run_draft: true,
  run_qa: true,
  auto_revise_on_qa_fail: false,
  max_qa_auto_revisions: 1,
  allow_web_search_on_revision: true,
  stage_timeout_minutes: 0,
  max_concurrent_runs: 3,
  qa_provider_id: "",
  qa_model: "",
  enforce_cross_vendor_qa: true,
  auto_publish_noindex: true,
  research_prompt: "",
  draft_prompt: "",
  qa_prompt: "",
  revision_prompt: "",
};

interface AuthSessionView {
  id: string;
  provider_id: string;
  state: "running" | "succeeded" | "failed" | "canceled";
  output: string;
  auth_urls: string[];
  device_codes: string[];
  exit_code: number;
  error?: string;
  started_at: string;
  finished_at?: string;
}

export default function CLIRunnerClient({
  initialProviders,
  initialSettings = { auto_run_cli: true, default_cli_provider: "" },
  initialSkills = [],
  initialLoopConfig,
  defaultLoopConfig,
}: {
  initialProviders: CLIProviderView[];
  initialSettings?: CLISettingsView;
  initialSkills?: InstalledSkillView[];
  initialLoopConfig?: LoopConfigView;
  defaultLoopConfig?: LoopConfigView;
}) {
  const [providers, setProviders] =
    useState<CLIProviderView[]>(initialProviders);
  const [autoRunCLI, setAutoRunCLI] = useState<boolean>(
    initialSettings.auto_run_cli
  );
  const [defaultCLI, setDefaultCLI] = useState<string>(
    initialSettings.default_cli_provider || ""
  );
  const [savingSettings, setSavingSettings] = useState(false);
  const [skills, setSkills] = useState<InstalledSkillView[]>(initialSkills);
  const [loopCfg, setLoopCfg] = useState<LoopConfigView>(
    initialLoopConfig || FALLBACK_LOOP_CONFIG
  );
  const [savingLoop, setSavingLoop] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [modelDrafts, setModelDrafts] = useState<Record<string, string>>(() =>
    Object.fromEntries(initialProviders.map((p) => [p.id, p.default_model || ""]))
  );
  const [customModelMode, setCustomModelMode] = useState<
    Record<string, boolean>
  >({});

  // Active interactive PTY login session
  const [authSession, setAuthSession] = useState<AuthSessionView | null>(null);
  const [authInput, setAuthInput] = useState("");
  const [copiedCode, setCopiedCode] = useState<string | null>(null);

  // Credentials / token editor for a chosen provider
  const [credProviderId, setCredProviderId] = useState<string | null>(null);
  const [envKey, setEnvKey] = useState("");
  const [envVal, setEnvVal] = useState("");
  const [authFileJSON, setAuthFileJSON] = useState("");
  const [defaultModelDraft, setDefaultModelDraft] = useState("");

  // Add custom CLI form
  const [showCustomForm, setShowCustomForm] = useState(false);
  const [customID, setCustomID] = useState("");
  const [customName, setCustomName] = useState("");
  const [customBin, setCustomBin] = useState("");
  const [customArgs, setCustomArgs] = useState("run");
  const [customLoginArgs, setCustomLoginArgs] = useState("login");
  const [customStdin, setCustomStdin] = useState(true);
  const [customOutMode, setCustomOutMode] = useState<
    "stdout" | "file" | "json_field"
  >("stdout");
  const [customJSONField, setCustomJSONField] = useState("");
  const [customModel, setCustomModel] = useState("");

  const refreshProviders = useCallback(async () => {
    const res = await fetch("/api/admin/cli/providers", { cache: "no-store" });
    if (res.ok) {
      const data = (await res.json()) as {
        providers?: CLIProviderView[];
        settings?: CLISettingsView;
        installed_skills?: InstalledSkillView[];
      };
      const nextProviders = data.providers || [];
      setProviders(nextProviders);
      setModelDrafts((prev) => {
        const next = { ...prev };
        for (const p of nextProviders) {
          next[p.id] = p.default_model || "";
        }
        return next;
      });
      if (data.settings) {
        setAutoRunCLI(data.settings.auto_run_cli);
        setDefaultCLI(data.settings.default_cli_provider || "");
      }
      if (data.installed_skills) {
        setSkills(data.installed_skills);
      }
    }
  }, []);

  async function saveLoopConfig(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    setSavingLoop(true);
    try {
      const res = await fetch("/api/admin/cli/loop-config", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(loopCfg),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        config?: LoopConfigView;
      };
      if (!res.ok) {
        setError(d.error || "Không thể lưu cấu hình vòng lặp AI");
        return;
      }
      if (d.config) setLoopCfg(d.config);
      setNotice(
        "Đã lưu cấu hình Vòng lặp E2E & Prompt! Mọi lần chạy E2E và sửa bài mới sẽ áp dụng ngay."
      );
    } finally {
      setSavingLoop(false);
    }
  }

  async function saveProviderModel(p: CLIProviderView, nextModel: string) {
    setError(null);
    setNotice(null);
    setBusyId(p.id);
    try {
      const upRes = await fetch("/api/admin/cli/providers", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          id: p.id,
          display_name: p.display_name,
          binary_name: p.binary_name,
          enabled: p.enabled,
          default_model: nextModel.trim(),
          exec_args: p.exec_args,
          login_args: p.login_args,
          stdin_prompt: p.stdin_prompt,
          output_mode: p.output_mode,
          output_json_field: p.output_json_field,
          notes: p.notes,
        }),
      });
      const d = (await upRes.json().catch(() => ({}))) as { error?: string };
      if (!upRes.ok) {
        setError(d.error || "Lưu model thất bại");
        return false;
      }
      await refreshProviders();
      setNotice(
        `Đã đặt model cho ${p.display_name}: ${nextModel.trim() || "Mặc định của CLI"}.`
      );
      return true;
    } finally {
      setBusyId(null);
    }
  }

  async function saveAutoRunSettings(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    setSavingSettings(true);
    try {
      const res = await fetch("/api/admin/cli/settings", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          auto_run_cli: autoRunCLI,
          default_cli_provider: defaultCLI,
        }),
      });
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        setError(d.error || "Không thể lưu thiết lập tự động chạy CLI");
        return;
      }
      // If a specific provider is selected and its model draft changed, persist it too.
      const activeProv = providers.find((p) => p.id === defaultCLI);
      if (
        activeProv &&
        (modelDrafts[activeProv.id] ?? activeProv.default_model ?? "").trim() !==
          (activeProv.default_model || "")
      ) {
        await saveProviderModel(
          activeProv,
          modelDrafts[activeProv.id] ?? activeProv.default_model ?? ""
        );
      } else {
        setNotice(
          autoRunCLI
            ? `Đã lưu thiết lập! AI mặc định: ${
                activeProv
                  ? `${activeProv.display_name}${activeProv.default_model ? ` (${activeProv.default_model})` : ""}`
                  : "Tự chọn CLI đã đăng nhập đầu tiên"
              }.`
            : "Đã TẮT tự động chạy AI CLI — bạn sẽ nhấn chạy thủ công cho từng job."
        );
      }
    } finally {
      setSavingSettings(false);
    }
  }

  // Poll active PTY auth session every 1.5s until it completes
  useEffect(() => {
    if (!authSession || authSession.state !== "running") {
      return;
    }
    const timer = setInterval(async () => {
      const res = await fetch(
        `/api/admin/cli/auth-sessions/${authSession.id}`,
        { cache: "no-store" }
      );
      if (!res.ok) return;
      const d = (await res.json()) as { session?: AuthSessionView };
      if (!d.session) return;
      setAuthSession(d.session);
      if (d.session.state !== "running") {
        void refreshProviders();
        if (d.session.state === "succeeded") {
          setNotice(
            `Đăng nhập ${d.session.provider_id} thành công! Bạn có thể chạy trực tiếp trong mục Handoff LLM.`
          );
        }
      }
    }, 1500);
    return () => clearInterval(timer);
  }, [authSession, refreshProviders]);

  async function startInteractiveAuth(p: CLIProviderView) {
    setError(null);
    setNotice(null);
    setBusyId(p.id);
    try {
      const res = await fetch(`/api/admin/cli/providers/${p.id}/auth/start`, {
        method: "POST",
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        session?: AuthSessionView;
      };
      if (!res.ok || !d.session) {
        setError(d.error || `Không thể bắt đầu đăng nhập ${p.display_name}`);
        return;
      }
      setAuthSession(d.session);
      setAuthInput("");
    } finally {
      setBusyId(null);
    }
  }

  async function sendAuthInput(e: FormEvent) {
    e.preventDefault();
    if (!authSession) return;
    setError(null);
    const res = await fetch(
      `/api/admin/cli/auth-sessions/${authSession.id}/input`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ input: authInput }),
      }
    );
    const d = (await res.json().catch(() => ({}))) as {
      error?: string;
      session?: AuthSessionView;
    };
    if (!res.ok) {
      setError(d.error || "Không gửi được mã xác nhận");
      return;
    }
    if (d.session) setAuthSession(d.session);
    setAuthInput("");
  }

  async function cancelAuthSession() {
    if (!authSession) return;
    const res = await fetch(
      `/api/admin/cli/auth-sessions/${authSession.id}/cancel`,
      { method: "POST" }
    );
    const d = (await res.json().catch(() => ({}))) as {
      session?: AuthSessionView;
    };
    if (d.session) setAuthSession(d.session);
  }

  function openCredPanel(p: CLIProviderView) {
    setCredProviderId(p.id);
    setEnvKey(p.token_env_keys[0] || "OPENAI_API_KEY");
    setEnvVal("");
    setAuthFileJSON("");
    setDefaultModelDraft(p.default_model || "");
    setError(null);
    setNotice(null);
  }

  async function saveCredentialsAndModel(e: FormEvent) {
    e.preventDefault();
    if (!credProviderId) return;
    const p = providers.find((item) => item.id === credProviderId);
    if (!p) return;

    setError(null);
    setNotice(null);
    setBusyId(p.id);
    try {
      // Save default model if changed
      if (defaultModelDraft.trim() !== (p.default_model || "")) {
        const upRes = await fetch("/api/admin/cli/providers", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            id: p.id,
            display_name: p.display_name,
            binary_name: p.binary_name,
            enabled: p.enabled,
            default_model: defaultModelDraft.trim(),
            exec_args: p.exec_args,
            login_args: p.login_args,
            stdin_prompt: p.stdin_prompt,
            output_mode: p.output_mode,
            output_json_field: p.output_json_field,
            notes: p.notes,
          }),
        });
        if (!upRes.ok) {
          const d = (await upRes.json().catch(() => ({}))) as {
            error?: string;
          };
          setError(d.error || "Lưu model mặc định thất bại");
          return;
        }
      }

      const envVars: Record<string, string> = {};
      if (envKey.trim() && envVal.trim()) {
        envVars[envKey.trim().toUpperCase()] = envVal.trim();
      }
      if (Object.keys(envVars).length > 0 || authFileJSON.trim()) {
        const res = await fetch(
          `/api/admin/cli/providers/${p.id}/credentials`,
          {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              env_vars: envVars,
              auth_file_content: authFileJSON.trim(),
            }),
          }
        );
        const d = (await res.json().catch(() => ({}))) as { error?: string };
        if (!res.ok) {
          setError(d.error || "Lưu thông tin xác thực thất bại");
          return;
        }
      }

      await refreshProviders();
      setNotice(`Đã cập nhật cấu hình & xác thực cho ${p.display_name}.`);
      setCredProviderId(null);
    } finally {
      setBusyId(null);
    }
  }

  async function logoutProvider(p: CLIProviderView) {
    setError(null);
    setNotice(null);
    setBusyId(p.id);
    try {
      const res = await fetch(`/api/admin/cli/providers/${p.id}/logout`, {
        method: "POST",
      });
      if (!res.ok) {
        setError(`Không thể đăng xuất ${p.display_name}`);
        return;
      }
      await refreshProviders();
      setNotice(`Đã xóa thông tin đăng nhập đã lưu của ${p.display_name}.`);
    } finally {
      setBusyId(null);
    }
  }

  async function deleteCustomProvider(p: CLIProviderView) {
    setError(null);
    setNotice(null);
    const res = await fetch(`/api/admin/cli/providers/${p.id}`, {
      method: "DELETE",
    });
    if (!res.ok) {
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      setError(d.error || "Không thể xóa CLI");
      return;
    }
    await refreshProviders();
    setNotice(`Đã xóa CLI tùy chỉnh ${p.display_name}.`);
  }

  async function handleCreateCustom(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    const execArgs = customArgs
      .split(/\s+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const loginArgs = customLoginArgs
      .split(/\s+/)
      .map((s) => s.trim())
      .filter(Boolean);

    const res = await fetch("/api/admin/cli/providers", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        id: customID.trim().toLowerCase(),
        display_name: customName.trim(),
        binary_name: customBin.trim(),
        enabled: true,
        default_model: customModel.trim(),
        exec_args: execArgs,
        login_args: loginArgs,
        stdin_prompt: customStdin,
        output_mode: customOutMode,
        output_json_field: customJSONField.trim(),
      }),
    });
    const d = (await res.json().catch(() => ({}))) as { error?: string };
    if (!res.ok) {
      setError(d.error || "Không thể thêm CLI tùy chỉnh");
      return;
    }
    await refreshProviders();
    setShowCustomForm(false);
    setCustomID("");
    setCustomName("");
    setCustomBin("");
    setNotice("Đã thêm CLI tùy chỉnh mới.");
  }

  const credProvider =
    providers.find((p) => p.id === credProviderId) || null;
  const authProvider = authSession
    ? providers.find((p) => p.id === authSession.provider_id) || null
    : null;

  return (
    <>
      <header className="bg-light-surface-card border-b border-light-admin-border px-gutter-lg h-16 flex items-center justify-between gap-4">
        <div>
          <h1 className="font-headline text-xl font-semibold">
            AI CLI &amp; Đăng nhập (Không cần SSH)
          </h1>
          <p className="text-xs text-light-admin-on-surface-variant">
            Kết nối Codex, Claude Code, Gemini CLI, OpenCode, Copilot hoặc CLI
            tùy chỉnh để chạy 1-click ngay trong Handoff LLM.
          </p>
        </div>
        <div className="flex items-center gap-2 text-xs">
          <button
            type="button"
            onClick={() => setShowCustomForm((v) => !v)}
            className="px-3 py-1.5 rounded border border-light-admin-border hover:border-primary font-medium"
          >
            {showCustomForm ? "Đóng form" : "+ Thêm CLI tùy chỉnh"}
          </button>
          <Link
            href="/admin/handoff"
            className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold"
          >
            Mở Handoff LLM →
          </Link>
        </div>
      </header>

      <main className="flex-1 p-gutter-lg flex flex-col gap-gutter-lg max-w-6xl">
        <div className="rounded-lg border border-primary-border bg-primary-container px-4 py-2.5 text-xs text-on-primary-container">
          <strong>Cơ chế an toàn:</strong> Mọi thông tin đăng nhập CLI được lưu
          riêng trong volume bền vững (<code>CLI_HOME</code>) nên không bị mất
          khi deploy lại. Hệ thống chỉ chạy đúng lệnh đăng nhập &amp; lệnh sinh
          kết quả đã đăng ký (không mở shell tự do), và tự động nhập kết quả vào
          Handoff ngay khi tiến trình CLI kết thúc.
        </div>

        {/* Auto-run CLI Settings + Synced Skills */}
        <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3 text-xs">
          <form
            onSubmit={saveAutoRunSettings}
            className="flex flex-wrap items-center justify-between gap-3"
          >
            <label className="flex items-center gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={autoRunCLI}
                onChange={(e) => setAutoRunCLI(e.target.checked)}
                className="rounded border-light-admin-border text-primary"
              />
              <span>
                <strong>Tự động chạy AI CLI ngay</strong> khi nhấn Nghiên cứu,
                Viết bản nháp hoặc QA (bỏ qua bước bấm Handoff thủ công)
              </span>
            </label>
            <div className="flex flex-wrap items-center gap-2">
              <select
                value={defaultCLI}
                onChange={(e) => setDefaultCLI(e.target.value)}
                className="rounded border border-light-admin-border bg-light-admin-surface px-2.5 py-1.5 text-xs font-medium"
                aria-label="Chọn AI CLI đã đăng nhập mặc định"
              >
                <option value="">
                  Tự chọn CLI đã đăng nhập đầu tiên (Mặc định)
                </option>
                <optgroup label="Đã đăng nhập (Sẵn sàng)">
                  {providers
                    .filter((p) => p.authenticated && p.installed)
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.display_name}
                        {p.default_model
                          ? ` — ${p.default_model}`
                          : " — mặc định CLI"}{" "}
                        ✓
                      </option>
                    ))}
                </optgroup>
                <optgroup label="Chưa đăng nhập / Chưa cài">
                  {providers
                    .filter((p) => !p.authenticated || !p.installed)
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.display_name} (
                        {!p.installed ? "chưa cài" : "chưa đăng nhập"})
                      </option>
                    ))}
                </optgroup>
              </select>

              {(() => {
                const activeProv = providers.find((p) => p.id === defaultCLI);
                if (!activeProv) return null;
                const avail = activeProv.available_models || [];
                const curVal =
                  modelDrafts[activeProv.id] ?? activeProv.default_model ?? "";
                return (
                  <select
                    value={
                      curVal === "" || avail.includes(curVal)
                        ? curVal
                        : "__custom__"
                    }
                    onChange={(e) => {
                      if (e.target.value === "__custom__") {
                        setCustomModelMode((prev) => ({
                          ...prev,
                          [activeProv.id]: true,
                        }));
                        return;
                      }
                      setModelDrafts((prev) => ({
                        ...prev,
                        [activeProv.id]: e.target.value,
                      }));
                    }}
                    className="rounded border border-light-admin-border bg-light-admin-surface px-2.5 py-1.5 font-code text-xs"
                    aria-label="Model của CLI mặc định"
                  >
                    <option value="">Model: Mặc định của CLI</option>
                    {avail.map((m) => (
                      <option key={m} value={m}>
                        Model: {m}
                      </option>
                    ))}
                    {curVal !== "" && !avail.includes(curVal) && (
                      <option value="__custom__">Model: {curVal}</option>
                    )}
                  </select>
                );
              })()}

              <button
                type="submit"
                disabled={savingSettings}
                className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-50"
              >
                {savingSettings ? "Đang lưu..." : "Lưu thiết lập"}
              </button>
            </div>
          </form>

          {skills.length > 0 && (
            <div className="border-t border-light-admin-border pt-2.5 flex flex-col gap-1.5">
              <div className="font-semibold text-[11px] uppercase tracking-wider text-light-admin-on-surface-variant">
                Skills đã cài &amp; đồng bộ vào Codex / Claude / Antigravity / Gemini (
                {skills.length})
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                {skills.map((sk) => (
                  <div
                    key={sk.name}
                    className="rounded border border-light-admin-border bg-light-admin-surface px-2.5 py-1.5 flex flex-col gap-0.5"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-code font-semibold text-primary">
                        {sk.name}
                      </span>
                      <span className="font-code text-[10px] text-light-admin-on-surface-variant">
                        {sk.targets.join(" · ")}
                      </span>
                    </div>
                    <span className="text-[11px] text-light-admin-on-surface-variant">
                      {sk.description}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </section>

        {/* E2E Loop & Prompt Fine-Tuning Studio */}
        <section
          id="loop-config"
          className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3 text-xs"
        >
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-light-admin-border pb-2">
            <div>
              <h2 className="font-headline text-base font-semibold">
                Cấu hình Vòng lặp E2E &amp; Tinh chỉnh Prompt
              </h2>
              <p className="text-xs text-light-admin-on-surface-variant">
                Điều khiển các bước chạy tự động khi nhấn «Chạy trọn gói AI (E2E)» trên Chủ đề &amp; SEO và tùy chỉnh chỉ dẫn riêng cho từng bước.
              </p>
            </div>
            {defaultLoopConfig && (
              <button
                type="button"
                onClick={() => setLoopCfg(defaultLoopConfig)}
                className="px-2.5 py-1 rounded border border-light-admin-border hover:border-primary text-xs font-medium"
              >
                Điền prompt gợi ý mặc định
              </button>
            )}
          </div>

          <form onSubmit={saveLoopConfig} className="flex flex-col gap-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2.5">
              {(
                [
                  ["auto_approve_topic", "1. Tự duyệt chủ đề khi chạy E2E"],
                  ["run_research", "2. Chạy AI Nghiên cứu web"],
                  ["run_draft", "3. Chạy AI Viết bản nháp VN"],
                  ["run_qa", "4. Chạy AI Kiểm định QA"],
                  [
                    "auto_revise_on_qa_fail",
                    "5. Tự sửa bài nếu QA chưa đạt",
                  ],
                  [
                    "allow_web_search_on_revision",
                    "Cho phép tìm web khi sửa bài",
                  ],
                ] as const
              ).map(([key, label]) => (
                <label
                  key={key}
                  className="flex items-center gap-2 rounded border border-light-admin-border bg-light-admin-surface px-3 py-2 cursor-pointer"
                >
                  <input
                    type="checkbox"
                    checked={Boolean(loopCfg[key])}
                    onChange={(e) =>
                      setLoopCfg((prev) => ({
                        ...prev,
                        [key]: e.target.checked,
                      }))
                    }
                    className="rounded border-light-admin-border text-primary"
                  />
                  <span className="font-medium">{label}</span>
                </label>
              ))}
            </div>

            {/* Cross-Vendor QA & Auto-Publish NoIndex Configuration */}
            <div className="rounded border border-primary/40 bg-primary-container/20 p-3 flex flex-col gap-3 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-semibold text-light-admin-on-surface">
                  QA chéo hãng (Cross-Vendor QA) &amp; Tự xuất bản noindex
                </span>
                <span className="font-code text-[11px] text-primary">
                  Chống AI tự chấm bài của chính mình
                </span>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
                <label className="flex items-start gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={Boolean(loopCfg.enforce_cross_vendor_qa)}
                    onChange={(e) =>
                      setLoopCfg((prev) => ({
                        ...prev,
                        enforce_cross_vendor_qa: e.target.checked,
                      }))
                    }
                    className="mt-0.5 rounded border-light-admin-border text-primary"
                  />
                  <span>
                    <strong className="block">
                      Bắt buộc mô hình QA khác hãng với mô hình viết bài
                    </strong>
                    <span className="text-[11px] text-light-admin-on-surface-variant">
                      VD: Viết bằng OpenAI GPT-5 → QA &amp; rà khuyến nghị bằng Anthropic Claude hoặc Google Gemini.
                    </span>
                  </span>
                </label>

                <label className="flex items-start gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={Boolean(loopCfg.auto_publish_noindex)}
                    onChange={(e) =>
                      setLoopCfg((prev) => ({
                        ...prev,
                        auto_publish_noindex: e.target.checked,
                      }))
                    }
                    className="mt-0.5 rounded border-light-admin-border text-primary"
                  />
                  <span>
                    <strong className="block">
                      Tự xuất bản ở chế độ noindex sau khi qua QA (0 cờ lỗi)
                    </strong>
                    <span className="text-[11px] text-light-admin-on-surface-variant">
                      Bài chỉ chuyển sang index khi biên tập viên kiểm tra đủ 3 luận điểm chính; bài bị «Báo nội dung sai» tự quay về noindex.
                    </span>
                  </span>
                </label>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <label className="flex flex-col gap-1">
                  <span className="font-medium">
                    Nhà cung cấp riêng cho bước QA (để trống = tự chọn hãng khác)
                  </span>
                  <select
                    value={loopCfg.qa_provider_id || ""}
                    onChange={(e) => {
                      const nextId = e.target.value;
                      const chosen = providers.find((p) => p.id === nextId);
                      setLoopCfg((prev) => ({
                        ...prev,
                        qa_provider_id: nextId,
                        qa_model: nextId
                          ? chosen?.default_model || ""
                          : "",
                      }));
                    }}
                    className="rounded border border-light-admin-border bg-light-surface-card px-2.5 py-1.5"
                  >
                    <option value="">
                      Tự động chọn hãng khác với mô hình viết bài (Khuyến nghị)
                    </option>
                    {providers
                      .filter((p) => p.installed && p.authenticated)
                      .map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.display_name} ✓
                        </option>
                      ))}
                  </select>
                </label>

                <label className="flex flex-col gap-1">
                  <span className="font-medium">
                    Model riêng cho bước QA (VD: anthropic/claude-sonnet-4.5 hoặc gemini-2.5-pro)
                  </span>
                  <input
                    list="qa-provider-models-datalist"
                    value={loopCfg.qa_model || ""}
                    onChange={(e) =>
                      setLoopCfg((prev) => ({
                        ...prev,
                        qa_model: e.target.value,
                      }))
                    }
                    placeholder="Để trống = tự chọn model khác hãng"
                    className="rounded border border-light-admin-border bg-light-surface-card px-2.5 py-1.5 font-code"
                  />
                  <datalist id="qa-provider-models-datalist">
                    {(
                      providers.find((p) => p.id === loopCfg.qa_provider_id)
                        ?.available_models || [
                        "anthropic/claude-sonnet-4.5",
                        "google/gemini-2.5-pro",
                        "openai/gpt-5",
                        "deepseek/deepseek-r1",
                      ]
                    ).map((m) => (
                      <option key={m} value={m} />
                    ))}
                  </datalist>
                </label>
              </div>
            </div>

            <div className="rounded border border-light-admin-border bg-light-admin-surface p-3 flex flex-col gap-2.5 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <label className="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={(loopCfg.max_concurrent_runs || 1) > 1}
                    onChange={(e) => {
                      const enable = e.target.checked;
                      setLoopCfg((prev) => ({
                        ...prev,
                        max_concurrent_runs: enable
                          ? Math.max(2, prev.max_concurrent_runs > 1 ? prev.max_concurrent_runs : 3)
                          : 1,
                      }));
                    }}
                    className="rounded border-light-admin-border text-primary"
                  />
                  <span className="font-semibold">
                    Cho phép chạy song song nhiều chủ đề cùng lúc
                  </span>
                </label>

                {(loopCfg.max_concurrent_runs || 1) > 1 ? (
                  <label className="flex items-center gap-2">
                    <span className="font-medium">
                      Số lượng song song tối đa (2–10):
                    </span>
                    <input
                      type="number"
                      min={2}
                      max={10}
                      value={loopCfg.max_concurrent_runs || 3}
                      onChange={(e) => {
                        const n = Math.min(10, Math.max(2, Number(e.target.value) || 2));
                        setLoopCfg((prev) => ({
                          ...prev,
                          max_concurrent_runs: n,
                        }));
                      }}
                      className="w-16 rounded border border-light-admin-border bg-light-surface-card px-2 py-1 font-code text-right"
                    />
                  </label>
                ) : (
                  <span className="font-code text-[11px] text-light-admin-on-surface-variant">
                    Đang chạy tuần tự (1 bài / lượt)
                  </span>
                )}
              </div>
              <p className="text-[11px] text-light-admin-on-surface-variant leading-relaxed">
                {(loopCfg.max_concurrent_runs || 1) > 1
                  ? `Ví dụ: bấm chạy 10 chủ đề khi đặt tối đa ${loopCfg.max_concurrent_runs} → ${loopCfg.max_concurrent_runs} chủ đề chạy song song ngay, các chủ đề còn lại tự vào hàng đợi FIFO và tự chạy tiếp ngay khi có chỗ trống. (AI API hỗ trợ tối đa 10 luồng; AI CLI trên VPS tối đa 3 luồng).`
                  : "Khi tắt chạy song song, bấm chạy nhiều chủ đề vẫn được: 1 chủ đề chạy trước và các chủ đề còn lại tự xếp hàng chờ nối tiếp."}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-4 text-xs">
              <label className="flex flex-wrap items-center gap-2">
                <span className="font-medium">
                  Giới hạn thời gian mỗi bước AI (phút):
                </span>
                <input
                  type="number"
                  min={0}
                  max={240}
                  value={
                    loopCfg.stage_timeout_minutes > 0
                      ? loopCfg.stage_timeout_minutes
                      : ""
                  }
                  placeholder="Không giới hạn"
                  onChange={(e) => {
                    const raw = e.target.value.trim();
                    const parsed = raw === "" ? 0 : Math.max(0, Number(raw) || 0);
                    setLoopCfg((prev) => ({
                      ...prev,
                      stage_timeout_minutes: parsed,
                    }));
                  }}
                  className="w-36 rounded border border-light-admin-border px-2.5 py-1 font-code"
                />
                <span className="text-[11px] text-light-admin-on-surface-variant">
                  (Để trống hoặc 0 = Không giới hạn thời gian)
                </span>
              </label>

              {loopCfg.auto_revise_on_qa_fail && (
                <label className="flex items-center gap-2">
                  <span className="font-medium">
                    Số lần tự sửa tối đa khi QA chưa đạt (0–2):
                  </span>
                  <input
                    type="number"
                    min={0}
                    max={2}
                    value={loopCfg.max_qa_auto_revisions}
                    onChange={(e) =>
                      setLoopCfg((prev) => ({
                        ...prev,
                        max_qa_auto_revisions: Number(e.target.value),
                      }))
                    }
                    className="w-16 rounded border border-light-admin-border px-2 py-1 font-code text-right"
                  />
                </label>
              )}
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <label className="flex flex-col gap-1">
                <span className="font-semibold">
                  Prompt bước Nghiên cứu (Research)
                </span>
                <textarea
                  rows={3}
                  value={loopCfg.research_prompt}
                  onChange={(e) =>
                    setLoopCfg((prev) => ({
                      ...prev,
                      research_prompt: e.target.value,
                    }))
                  }
                  placeholder={
                    defaultLoopConfig?.research_prompt ||
                    "Chỉ dẫn thêm cho AI khi tìm tài liệu chính thức..."
                  }
                  className="rounded border border-light-admin-border p-2.5 text-xs"
                />
              </label>

              <label className="flex flex-col gap-1">
                <span className="font-semibold">
                  Prompt bước Viết bản nháp (Draft)
                </span>
                <textarea
                  rows={3}
                  value={loopCfg.draft_prompt}
                  onChange={(e) =>
                    setLoopCfg((prev) => ({
                      ...prev,
                      draft_prompt: e.target.value,
                    }))
                  }
                  placeholder={
                    defaultLoopConfig?.draft_prompt ||
                    "Chỉ dẫn giọng văn, cấu trúc bài viết tiếng Việt..."
                  }
                  className="rounded border border-light-admin-border p-2.5 text-xs"
                />
              </label>

              <label className="flex flex-col gap-1">
                <span className="font-semibold">
                  Prompt bước Kiểm định (QA)
                </span>
                <textarea
                  rows={3}
                  value={loopCfg.qa_prompt}
                  onChange={(e) =>
                    setLoopCfg((prev) => ({
                      ...prev,
                      qa_prompt: e.target.value,
                    }))
                  }
                  placeholder={
                    defaultLoopConfig?.qa_prompt ||
                    "Tiêu chí chấm điểm và bắt lỗi QA..."
                  }
                  className="rounded border border-light-admin-border p-2.5 text-xs"
                />
              </label>

              <label className="flex flex-col gap-1">
                <span className="font-semibold">
                  Prompt nền khi AI Sửa bài theo góp ý Admin (Revision)
                </span>
                <textarea
                  rows={3}
                  value={loopCfg.revision_prompt}
                  onChange={(e) =>
                    setLoopCfg((prev) => ({
                      ...prev,
                      revision_prompt: e.target.value,
                    }))
                  }
                  placeholder={
                    defaultLoopConfig?.revision_prompt ||
                    "Nguyên tắc giữ phong cách & cấu trúc khi AI sửa lại bài..."
                  }
                  className="rounded border border-light-admin-border p-2.5 text-xs"
                />
              </label>
            </div>

            <div className="flex justify-end">
              <button
                type="submit"
                disabled={savingLoop}
                className="px-4 py-2 rounded bg-primary text-on-primary font-semibold disabled:opacity-50"
              >
                {savingLoop ? "Đang lưu..." : "Lưu cấu hình Vòng lặp & Prompt"}
              </button>
            </div>
          </form>
        </section>

        {notice && (
          <div className="rounded border border-success bg-success-container px-4 py-2 text-xs text-on-success-container">
            {notice}
          </div>
        )}
        {error && (
          <div className="rounded border border-danger bg-danger-container px-4 py-2 text-xs text-on-danger-container">
            {error}
          </div>
        )}

        {/* Live Interactive PTY Auth Session Panel */}
        {authSession && (
          <section className="bg-light-surface-card border-2 border-primary rounded-lg p-gutter-md flex flex-col gap-3">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-light-admin-border pb-2">
              <div className="flex items-center gap-2 text-sm font-semibold">
                <span>
                  Phiên đăng nhập:{" "}
                  {authProvider?.display_name || authSession.provider_id}
                </span>
                <span
                  className={`px-2 py-0.5 rounded-full font-code text-[11px] ${
                    authSession.state === "running"
                      ? "bg-amber-container text-on-amber-container"
                      : authSession.state === "succeeded"
                        ? "bg-success-container text-on-success-container"
                        : "bg-danger-container text-on-danger-container"
                  }`}
                >
                  {authSession.state}
                </span>
              </div>
              <div className="flex items-center gap-2 text-xs">
                {authSession.state === "running" ? (
                  <button
                    type="button"
                    onClick={cancelAuthSession}
                    className="px-2.5 py-1 rounded border border-danger text-danger font-medium"
                  >
                    Hủy phiên
                  </button>
                ) : (
                  <button
                    type="button"
                    onClick={() => setAuthSession(null)}
                    className="px-2.5 py-1 rounded border border-light-admin-border font-medium"
                  >
                    Đóng
                  </button>
                )}
              </div>
            </div>

            {/* Extracted clickable OAuth URLs and Device Codes */}
            {(authSession.auth_urls.length > 0 ||
              authSession.device_codes.length > 0) && (
              <div className="flex flex-wrap items-center gap-3 rounded bg-light-admin-surface border border-light-admin-border p-3 text-xs">
                {authSession.auth_urls.map((u) => (
                  <a
                    key={u}
                    href={u}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold hover:opacity-90"
                  >
                    Mở trang đăng nhập ↗
                  </a>
                ))}
                {authSession.device_codes.map((code) => (
                  <button
                    key={code}
                    type="button"
                    onClick={async () => {
                      await navigator.clipboard.writeText(code).catch(() => {});
                      setCopiedCode(code);
                      setTimeout(() => setCopiedCode(null), 2000);
                    }}
                    className="px-3 py-1.5 rounded border border-primary bg-light-surface-card font-code font-bold text-sm tracking-wider"
                  >
                    {code}{" "}
                    <span className="font-sans text-[11px] font-normal text-primary">
                      {copiedCode === code ? "(Đã chép)" : "(Nhấn để chép)"}
                    </span>
                  </button>
                ))}
              </div>
            )}

            <pre className="max-h-60 overflow-auto rounded bg-[#141414] text-[#F3F1EC] p-3 font-code text-[11px] whitespace-pre-wrap">
              {authSession.output || "Đang khởi chạy lệnh đăng nhập..."}
            </pre>

            {authSession.state === "running" && (
              <form
                onSubmit={sendAuthInput}
                className="flex flex-wrap items-center gap-2 text-xs"
              >
                <input
                  type="text"
                  value={authInput}
                  onChange={(e) => setAuthInput(e.target.value)}
                  placeholder="Nếu CLI yêu cầu dán mã xác nhận OAuth hoặc nhấn Enter, nhập tại đây..."
                  className="flex-1 min-w-[260px] rounded border border-light-admin-border px-3 py-1.5 font-code"
                />
                <button
                  type="submit"
                  className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold"
                >
                  Gửi tới CLI
                </button>
              </form>
            )}
          </section>
        )}

        {/* Credentials / Token / Model Configuration Drawer */}
        {credProvider && (
          <section className="bg-light-surface-card border border-primary rounded-lg p-gutter-md flex flex-col gap-3">
            <div className="flex items-center justify-between border-b border-light-admin-border pb-2">
              <h2 className="font-headline text-sm font-semibold">
                Cấu hình Token / File JSON &amp; Model —{" "}
                {credProvider.display_name}
              </h2>
              <button
                type="button"
                onClick={() => setCredProviderId(null)}
                className="text-xs text-light-admin-on-surface-variant hover:text-light-admin-on-surface"
              >
                Đóng
              </button>
            </div>
            <p className="text-xs text-light-admin-on-surface-variant">
              {credProvider.auth_hint}
            </p>
            <form
              onSubmit={saveCredentialsAndModel}
              className="flex flex-col gap-3 text-xs"
            >
              <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                <label className="flex flex-col gap-1">
                  <span className="font-medium">
                    Model mặc định (để trống = mặc định của CLI)
                  </span>
                  <input
                    list="provider-models-datalist"
                    value={defaultModelDraft}
                    onChange={(e) => setDefaultModelDraft(e.target.value)}
                    placeholder="VD: gpt-6.2-sol / claude-sonnet-4-6 / gemini-2.5-pro"
                    className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                  />
                  <datalist id="provider-models-datalist">
                    {(credProvider.available_models || []).map((m) => (
                      <option key={m} value={m} />
                    ))}
                  </datalist>
                </label>
                <label className="flex flex-col gap-1">
                  <span className="font-medium">Biến môi trường Token/Key</span>
                  <input
                    value={envKey}
                    onChange={(e) => setEnvKey(e.target.value)}
                    placeholder="OPENAI_API_KEY / CLAUDE_CODE_OAUTH_TOKEN"
                    className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                  />
                </label>
                <label className="flex flex-col gap-1">
                  <span className="font-medium">
                    Giá trị mới (không hiển thị lại sau khi lưu)
                  </span>
                  <input
                    type="password"
                    value={envVal}
                    onChange={(e) => setEnvVal(e.target.value)}
                    placeholder="Dán token hoặc API key..."
                    className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                  />
                </label>
              </div>

              {credProvider.auth_file_rel_path && (
                <label className="flex flex-col gap-1">
                  <span className="font-medium">
                    Hoặc dán nội dung file JSON xác thực (lưu vào{" "}
                    <code className="font-code">
                      ~/{credProvider.auth_file_rel_path}
                    </code>{" "}
                    với quyền 0600)
                  </span>
                  <textarea
                    rows={4}
                    value={authFileJSON}
                    onChange={(e) => setAuthFileJSON(e.target.value)}
                    placeholder='{"access_token": "...", ...}'
                    className="rounded border border-light-admin-border p-2.5 font-code text-[11px]"
                  />
                </label>
              )}

              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setCredProviderId(null)}
                  className="px-3 py-1.5 rounded border border-light-admin-border"
                >
                  Hủy
                </button>
                <button
                  type="submit"
                  disabled={busyId === credProvider.id}
                  className="px-4 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-50"
                >
                  Lưu cấu hình
                </button>
              </div>
            </form>
          </section>
        )}

        {/* Add Custom CLI Form */}
        {showCustomForm && (
          <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3">
            <h2 className="font-headline text-sm font-semibold">
              Đăng ký thêm AI CLI tùy chỉnh
            </h2>
            <form
              onSubmit={handleCreateCustom}
              className="grid grid-cols-1 md:grid-cols-3 gap-3 text-xs"
            >
              <label className="flex flex-col gap-1">
                <span className="font-medium">ID (chữ thường, không dấu)</span>
                <input
                  required
                  value={customID}
                  onChange={(e) => setCustomID(e.target.value)}
                  placeholder="qwen-code"
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Tên hiển thị</span>
                <input
                  required
                  value={customName}
                  onChange={(e) => setCustomName(e.target.value)}
                  placeholder="Qwen Code CLI"
                  className="rounded border border-light-admin-border px-2.5 py-1.5"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Tên lệnh binary</span>
                <input
                  required
                  value={customBin}
                  onChange={(e) => setCustomBin(e.target.value)}
                  placeholder="qwen"
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">
                  Tham số chạy (hỗ trợ {"{prompt_file}"}, {"{output_file}"})
                </span>
                <input
                  value={customArgs}
                  onChange={(e) => setCustomArgs(e.target.value)}
                  placeholder="-p --output-format json"
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">
                  Tham số đăng nhập PTY (để trống nếu dùng key)
                </span>
                <input
                  value={customLoginArgs}
                  onChange={(e) => setCustomLoginArgs(e.target.value)}
                  placeholder="auth login"
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Model mặc định</span>
                <input
                  value={customModel}
                  onChange={(e) => setCustomModel(e.target.value)}
                  placeholder="(tùy chọn)"
                  className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="font-medium">Cách đọc kết quả</span>
                <select
                  value={customOutMode}
                  onChange={(e) =>
                    setCustomOutMode(
                      e.target.value as "stdout" | "file" | "json_field"
                    )
                  }
                  className="rounded border border-light-admin-border px-2.5 py-1.5"
                >
                  <option value="stdout">stdout (văn bản trực tiếp)</option>
                  <option value="file">file ({"{output_file}"})</option>
                  <option value="json_field">json_field (trích từ JSON)</option>
                </select>
              </label>
              {customOutMode === "json_field" && (
                <label className="flex flex-col gap-1">
                  <span className="font-medium">Tên trường JSON</span>
                  <input
                    required
                    value={customJSONField}
                    onChange={(e) => setCustomJSONField(e.target.value)}
                    placeholder="result hoặc response"
                    className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
                  />
                </label>
              )}
              <label className="flex items-center gap-2 pt-5">
                <input
                  type="checkbox"
                  checked={customStdin}
                  onChange={(e) => setCustomStdin(e.target.checked)}
                />
                <span>Truyền Prompt Pack qua stdin</span>
              </label>
              <div className="md:col-span-3 flex justify-end gap-2">
                <button
                  type="submit"
                  className="px-4 py-1.5 rounded bg-primary text-on-primary font-semibold"
                >
                  Lưu CLI tùy chỉnh
                </button>
              </div>
            </form>
          </section>
        )}

        {/* Providers Grid — split cleanly into Direct HTTP APIs (parallel) and Local CLIs */}
        {(
          [
            {
              key: "http_api",
              title: "⚡ AI API trực tiếp (OpenRouter, OpenAI, Google AI Studio, DeepSeek)",
              subtitle:
                "Chạy song song nhiều chủ đề cùng lúc, không lo lỗi đăng nhập OAuth, tự bật tìm web ở bước Nghiên cứu và tự ghi chi phí thực tế vào /admin/costs.",
              items: providers.filter((p) => p.transport === "http_api"),
            },
            {
              key: "cli",
              title: "💻 AI CLI trên máy chủ (Codex, Claude Code, Antigravity agy, ...)",
              subtitle:
                "Dùng trực tiếp gói thuê bao sẵn có (ChatGPT Plus/Pro, Claude Pro/Max, Google Antigravity) — 0đ phí API phát sinh.",
              items: providers.filter((p) => p.transport !== "http_api"),
            },
          ] as const
        ).map((group) =>
          group.items.length === 0 ? null : (
            <section key={group.key} className="flex flex-col gap-3">
              <div className="flex flex-col gap-0.5">
                <h2 className="font-headline text-base font-semibold">
                  {group.title}
                </h2>
                <p className="text-xs text-light-admin-on-surface-variant">
                  {group.subtitle}
                </p>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-gutter-md">
                {group.items.map((p) => {
                  const isAPI = p.transport === "http_api";
                  return (
                    <article
                      key={p.id}
                      className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col justify-between gap-3"
                    >
                      <div className="flex flex-col gap-2">
                        <div className="flex flex-wrap items-start justify-between gap-2">
                          <div>
                            <h3 className="font-headline text-base font-semibold">
                              {p.display_name}
                            </h3>
                            <div className="font-code text-[11px] text-light-admin-on-surface-variant">
                              {isAPI
                                ? p.api_base_url || "HTTP API"
                                : p.binary_name}
                              {!isAPI && p.version ? ` · ${p.version}` : ""}
                              {p.default_model
                                ? ` · model: ${p.default_model}`
                                : ""}
                            </div>
                          </div>
                          <div className="flex flex-wrap gap-1.5 text-[11px] font-code">
                            <span
                              className={`px-2 py-0.5 rounded-full font-semibold ${
                                p.installed
                                  ? "bg-success-container text-on-success-container"
                                  : "bg-light-admin-surface text-light-admin-on-surface-variant border border-light-admin-border"
                              }`}
                            >
                              {isAPI
                                ? "HTTP API"
                                : p.installed
                                  ? "Đã cài đặt"
                                  : "Chưa cài"}
                            </span>
                            <span
                              className={`px-2 py-0.5 rounded-full font-semibold ${
                                p.authenticated
                                  ? "bg-primary-container text-on-primary-container"
                                  : "bg-amber-container text-on-amber-container"
                              }`}
                            >
                              {p.authenticated
                                ? isAPI
                                  ? `Đã nhập Key (${p.auth_source})`
                                  : `Đã đăng nhập (${p.auth_source})`
                                : isAPI
                                  ? "Chưa nhập Key"
                                  : "Chưa đăng nhập"}
                            </span>
                          </div>
                        </div>

                        <p className="text-xs text-light-admin-on-surface-variant leading-relaxed">
                          {p.auth_hint}
                        </p>

                        {!p.installed && p.install_hint && (
                          <div className="text-[11px] font-code bg-light-admin-surface border border-light-admin-border rounded px-2.5 py-1.5 text-light-admin-on-surface-variant">
                            Cài trên server: {p.install_hint}
                          </div>
                        )}

                        {p.saved_env_keys && p.saved_env_keys.length > 0 && (
                          <div className="text-[11px] text-light-admin-on-surface-variant">
                            Đã lưu key:{" "}
                            <code className="font-code">
                              {p.saved_env_keys.join(", ")}
                            </code>
                          </div>
                        )}

                        {/* Inline per-provider model picker */}
                        <div className="flex flex-wrap items-center gap-1.5 pt-1 text-xs">
                          <span className="text-[11px] font-medium text-light-admin-on-surface-variant">
                            Model:
                          </span>
                          {(() => {
                            const avail = p.available_models || [];
                            const draftVal =
                              modelDrafts[p.id] ?? p.default_model ?? "";
                            const isCustom =
                              Boolean(customModelMode[p.id]) ||
                              (draftVal !== "" && !avail.includes(draftVal));
                            const dirty =
                              draftVal.trim() !== (p.default_model || "");
                            return (
                              <>
                                {!isCustom && avail.length > 0 ? (
                                  <select
                                    value={draftVal}
                                    onChange={(e) => {
                                      if (e.target.value === "__custom__") {
                                        setCustomModelMode((prev) => ({
                                          ...prev,
                                          [p.id]: true,
                                        }));
                                        return;
                                      }
                                      setModelDrafts((prev) => ({
                                        ...prev,
                                        [p.id]: e.target.value,
                                      }));
                                    }}
                                    className="flex-1 min-w-[160px] rounded border border-light-admin-border bg-light-admin-surface px-2 py-1 font-code text-[11px]"
                                  >
                                    {!isAPI && (
                                      <option value="">Mặc định của CLI</option>
                                    )}
                                    {avail.map((m) => (
                                      <option key={m} value={m}>
                                        {m}
                                      </option>
                                    ))}
                                    <option value="__custom__">
                                      + Nhập tên model tùy chỉnh...
                                    </option>
                                  </select>
                                ) : (
                                  <input
                                    value={draftVal}
                                    onChange={(e) =>
                                      setModelDrafts((prev) => ({
                                        ...prev,
                                        [p.id]: e.target.value,
                                      }))
                                    }
                                    placeholder="Nhập tên model (VD: openai/gpt-5)"
                                    className="flex-1 min-w-[160px] rounded border border-light-admin-border bg-light-admin-surface px-2 py-1 font-code text-[11px]"
                                  />
                                )}
                                {isCustom && avail.length > 0 && (
                                  <button
                                    type="button"
                                    onClick={() =>
                                      setCustomModelMode((prev) => ({
                                        ...prev,
                                        [p.id]: false,
                                      }))
                                    }
                                    className="px-1.5 py-1 rounded border border-light-admin-border text-[10px]"
                                    title="Chọn từ danh sách gợi ý"
                                  >
                                    Danh sách
                                  </button>
                                )}
                                <button
                                  type="button"
                                  disabled={busyId === p.id || !dirty}
                                  onClick={() => saveProviderModel(p, draftVal)}
                                  className="px-2.5 py-1 rounded border border-primary text-primary text-[11px] font-medium disabled:opacity-40"
                                >
                                  Lưu model
                                </button>
                              </>
                            );
                          })()}
                        </div>
                      </div>

                      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-light-admin-border pt-3 text-xs">
                        <div className="flex flex-wrap items-center gap-2">
                          {p.supports_pty_auth && (
                            <button
                              type="button"
                              disabled={!p.installed || busyId === p.id}
                              onClick={() => startInteractiveAuth(p)}
                              className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-40"
                            >
                              {busyId === p.id
                                ? "Đang mở..."
                                : p.authenticated
                                  ? "Đăng nhập lại (OAuth)"
                                  : "Đăng nhập (Device / OAuth)"}
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => {
                              openCredPanel(p);
                              window.scrollTo({ top: 320, behavior: "smooth" });
                            }}
                            className={
                              isAPI
                                ? "px-3 py-1.5 rounded bg-primary text-on-primary font-semibold"
                                : "px-3 py-1.5 rounded border border-light-admin-border hover:border-primary font-medium"
                            }
                          >
                            {isAPI
                              ? p.authenticated
                                ? "Đổi API Key & Model"
                                : "Nhập API Key & Model"
                              : "Token / JSON / Model"}
                          </button>
                        </div>

                        <div className="flex items-center gap-2">
                          {p.authenticated && (
                            <button
                              type="button"
                              disabled={busyId === p.id}
                              onClick={() => logoutProvider(p)}
                              className="text-danger hover:underline"
                            >
                              {isAPI ? "Xóa Key" : "Đăng xuất"}
                            </button>
                          )}
                          {!p.is_builtin && (
                            <button
                              type="button"
                              onClick={() => deleteCustomProvider(p)}
                              className="text-danger hover:underline"
                            >
                              Xóa
                            </button>
                          )}
                        </div>
                      </div>
                    </article>
                  );
                })}
              </div>
            </section>
          )
        )}
      </main>
    </>
  );
}
