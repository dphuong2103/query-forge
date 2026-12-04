"use client";

import { useState } from "react";

export interface PromptVersionRow {
  id: string;
  stage: string;
  version: number;
  model_provider: string;
  model_name: string;
  system_prompt?: string;
  is_active: boolean;
}

const DEFAULT_MODELS: Record<string, string> = {
  mock: "grounded-mock-v1",
  openai: "gpt-4o-mini",
  anthropic: "claude-3-5-sonnet-latest",
  gemini: "gemini-2.0-flash",
};

const LLM_STEPS = [
  { key: "query_mapping", label: "Ánh xạ truy vấn VN (query_mapping)" },
  {
    key: "scoring_classifiers",
    label: "Phân loại & chấm điểm [AI Est] (scoring_classifiers)",
  },
  { key: "research", label: "Nghiên cứu nguồn (research)" },
  { key: "draft", label: "Viết bản nháp (draft)" },
  { key: "qa", label: "Kiểm định QA (qa)" },
] as const;

export default function PromptsManagerClient({
  initialPrompts,
  siteId = "",
  initialStepModes = {
    query_mapping: "handoff",
    scoring_classifiers: "handoff",
    research: "handoff",
    draft: "handoff",
    qa: "handoff",
  },
  configuredApiProviders = { openai: false, anthropic: false, gemini: false },
}: {
  initialPrompts: PromptVersionRow[];
  siteId?: string;
  initialStepModes?: Record<string, "handoff" | "api">;
  configuredApiProviders?: Record<string, boolean>;
}) {
  const [prompts, setPrompts] = useState<PromptVersionRow[]>(initialPrompts);
  const [stepModes, setStepModes] =
    useState<Record<string, "handoff" | "api">>(initialStepModes);
  const [savingModes, setSavingModes] = useState(false);
  const [stage, setStage] = useState<
    "query_mapping" | "scoring_classifiers" | "research" | "draft" | "qa"
  >("research");
  const [provider, setProvider] = useState<
    "mock" | "openai" | "anthropic" | "gemini"
  >("mock");
  const [modelName, setModelName] = useState(DEFAULT_MODELS.mock);
  const [systemPrompt, setSystemPrompt] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const anyKeyConfigured =
    configuredApiProviders.openai ||
    configuredApiProviders.anthropic ||
    configuredApiProviders.gemini;

  async function saveStepModes() {
    if (!siteId) return;
    setSavingModes(true);
    setNotice(null);
    setError(null);
    try {
      const res = await fetch(`/api/admin/sites/${siteId}/settings`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ llm_step_modes_json: stepModes }),
      });
      const d = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        setError(d.error || "Không thể lưu chế độ từng bước LLM");
        return;
      }
      setNotice("Đã lưu chế độ thực thi LLM (handoff / api) cho từng bước.");
    } finally {
      setSavingModes(false);
    }
  }

  async function refreshPrompts() {
    const res = await fetch("/api/admin/prompts", { cache: "no-store" });
    if (res.ok) {
      const data = (await res.json()) as { prompts: PromptVersionRow[] };
      setPrompts(data.prompts || []);
    }
  }

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setNotice(null);
    setError(null);
    try {
      const res = await fetch("/api/admin/prompts", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          stage,
          model_provider: provider,
          model_name: modelName.trim(),
          system_prompt: systemPrompt.trim(),
        }),
      });
      const d = (await res.json().catch(() => ({}))) as {
        error?: string;
        prompt?: PromptVersionRow;
      };
      if (!res.ok) {
        setError(d.error || "Không thể tạo phiên bản prompt");
        return;
      }
      await refreshPrompts();
      setSystemPrompt("");
      setNotice(
        `Đã kích hoạt prompt ${stage} v${d.prompt?.version || ""} (${provider} / ${modelName.trim()}).`
      );
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="flex flex-col gap-gutter-lg">
      {/* Per-Step LLM Mode Configuration */}
      <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="font-headline text-sm font-semibold">
              Chế độ thực thi LLM theo từng bước (Mặc định: Handoff · Zero API Key)
            </h2>
            <p className="text-[11px] text-light-admin-on-surface-variant">
              Chế độ <code>handoff</code> tạo Prompt Pack tự chứa để copy/tải vào Claude, ChatGPT, Gemini hoặc Claude Code / Codex. Chế độ <code>api</code> chỉ hoạt động khi đã cấu hình API key và chịu trần ngân sách USD.
            </p>
          </div>
          <div className="flex items-center gap-2 text-[11px] font-code">
            {(["anthropic", "openai", "gemini"] as const).map((p) => (
              <span
                key={p}
                className={`px-2 py-0.5 rounded border ${
                  configuredApiProviders[p]
                    ? "bg-success-container text-on-success-container border-success"
                    : "bg-light-admin-surface text-light-admin-on-surface-variant border-light-admin-border"
                }`}
              >
                {p}: {configuredApiProviders[p] ? "KEY OK" : "NO KEY"}
              </span>
            ))}
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-5 gap-2.5 text-xs">
          {LLM_STEPS.map((s) => (
            <label
              key={s.key}
              className="border border-light-admin-border rounded p-2.5 flex flex-col gap-1.5 bg-light-admin-surface"
            >
              <span className="font-medium text-[11px] leading-4">
                {s.label}
              </span>
              <select
                value={stepModes[s.key] || "handoff"}
                onChange={(e) =>
                  setStepModes((prev) => ({
                    ...prev,
                    [s.key]: e.target.value as "handoff" | "api",
                  }))
                }
                className="rounded border border-light-admin-border bg-light-surface-card px-2 py-1 font-code text-xs"
              >
                <option value="handoff">handoff (mặc định)</option>
                <option value="api">
                  api {anyKeyConfigured ? "(tùy chọn)" : "(cần API key)"}
                </option>
              </select>
            </label>
          ))}
        </div>

        <div className="flex items-center justify-between gap-2 text-xs">
          <span className="text-[11px] text-light-admin-on-surface-variant">
            Chế độ <strong>handoff</strong> hỗ trợ chạy 1-click qua AI CLI đã đăng nhập (/admin/cli) hoặc sao chép Prompt Pack thủ công; chế độ <strong>api</strong> gọi trực tiếp API key của nhà cung cấp.
          </span>
          <button
            type="button"
            disabled={savingModes || !siteId}
            onClick={saveStepModes}
            className="px-3 py-1.5 rounded bg-primary text-on-primary font-semibold disabled:opacity-50"
          >
            {savingModes ? "Đang lưu..." : "Lưu chế độ từng bước"}
          </button>
        </div>
      </section>

      {/* Prompt Versions */}
      <section className="bg-light-surface-card border border-light-admin-border rounded-lg p-gutter-md flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-headline text-sm font-semibold">
            Phiên bản Prompt &amp; Định tuyến Model AI theo giai đoạn
          </h2>
          <span className="text-[11px] text-light-admin-on-surface-variant">
            System prompt được nhúng trực tiếp vào cả Prompt Pack (handoff) lẫn lệnh gọi API (khi bật api)
          </span>
        </div>

        {notice && (
          <div className="rounded border border-primary-border bg-primary-container px-3 py-2 text-xs text-on-primary-container">
            {notice}
          </div>
        )}
        {error && (
          <div className="rounded border border-danger bg-danger-container px-3 py-2 text-xs text-on-danger-container">
            {error}
          </div>
        )}

        <div className="grid grid-cols-1 md:grid-cols-3 gap-3 text-xs">
          {prompts.map((p) => (
            <div
              key={p.id}
              className={`border rounded p-3 flex flex-col gap-1 ${
                p.is_active
                  ? "border-primary bg-primary-container/30"
                  : "border-light-admin-border opacity-70"
              }`}
            >
              <div className="flex justify-between font-semibold">
                <span className="uppercase">{p.stage}</span>
                <span className="font-code text-primary">
                  v{p.version} {p.is_active ? "· active" : ""}
                </span>
              </div>
              <div className="font-code text-[11px] text-light-admin-on-surface-variant">
                {p.model_provider} / {p.model_name}
              </div>
            </div>
          ))}
        </div>

        <form
          onSubmit={handleCreate}
          className="border-t border-light-admin-border pt-3 grid grid-cols-1 md:grid-cols-12 gap-3 text-xs items-end"
        >
          <label className="md:col-span-2 flex flex-col gap-1">
            <span className="font-medium">Giai đoạn</span>
            <select
              value={stage}
              onChange={(e) =>
                setStage(
                  e.target.value as
                    | "query_mapping"
                    | "scoring_classifiers"
                    | "research"
                    | "draft"
                    | "qa"
                )
              }
              className="rounded border border-light-admin-border px-2.5 py-1.5"
            >
              <option value="query_mapping">query_mapping</option>
              <option value="scoring_classifiers">scoring_classifiers</option>
              <option value="research">research</option>
              <option value="draft">draft</option>
              <option value="qa">qa</option>
            </select>
          </label>

          <label className="md:col-span-2 flex flex-col gap-1">
            <span className="font-medium">API Provider</span>
            <select
              value={provider}
              onChange={(e) => {
                const next = e.target.value as
                  | "mock"
                  | "openai"
                  | "anthropic"
                  | "gemini";
                setProvider(next);
                setModelName(DEFAULT_MODELS[next]);
              }}
              className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
            >
              <option value="mock">mock</option>
              <option value="openai">openai</option>
              <option value="anthropic">anthropic</option>
              <option value="gemini">gemini</option>
            </select>
          </label>

          <label className="md:col-span-3 flex flex-col gap-1">
            <span className="font-medium">Model Name</span>
            <input
              required
              value={modelName}
              onChange={(e) => setModelName(e.target.value)}
              className="rounded border border-light-admin-border px-2.5 py-1.5 font-code"
            />
          </label>

          <label className="md:col-span-3 flex flex-col gap-1">
            <span className="font-medium">System Prompt</span>
            <input
              required
              value={systemPrompt}
              onChange={(e) => setSystemPrompt(e.target.value)}
              placeholder="Hướng dẫn kiểm chứng nguồn chính thức..."
              className="rounded border border-light-admin-border px-2.5 py-1.5"
            />
          </label>

          <button
            type="submit"
            disabled={submitting}
            className="md:col-span-2 py-2 px-3 rounded bg-primary text-on-primary font-semibold disabled:opacity-50"
          >
            {submitting ? "Đang lưu..." : "Tạo & kích hoạt"}
          </button>
        </form>
      </section>
    </div>
  );
}
