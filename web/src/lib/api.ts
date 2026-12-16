import type { LLMCachePolicy, LLMPolicyInput } from "@/lib/types";
// Real backend client. /api/* is proxied to the Go backend (next.config rewrites).
// Returns the domain types in lib/types.ts. Shapes match the backend handlers;
// a few fields the backend serializes differently (e.g. created_at as a unix int)
// are passed through and formatted at the call site.

import { t } from "@/i18n";
import { ApiError, apiFetch, errorMessage, getToken } from "@/lib/api-fetch";
import { clearSession } from "@/lib/auth";
import type { ChatMention } from "@/lib/chat-mentions";
import { MOCK } from "@/lib/mock/enabled";
import { mockHandle } from "@/lib/mock/handler";
import { SSEStream } from "@/lib/sse";
import type {
  ActiveFindingRetest,
  Activity,
  Agent,
  AgentDetail,
  AgentTrigger,
  ArchiveBatchItem,
  Asset,
  AssetInterceptRule,
  AssetInterceptRuleInput,
  Audit,
  BatchCategoryItem,
  BatchControlItem,
  ChatAttachment,
  ChatBridge,
  ChatBridgeIdentity,
  CommandRecord,
  Company,
  CompanyScopeMutation,
  CompanyScopeRule,
  Conversation,
  ConvTokenSummary,
  CoverageAssetRefs,
  CoverageFrontierReport,
  CoverageGraphData,
  CoverageProfile,
  DailyTokenBucket,
  DeleteTaskOptions,
  DeleteTaskResult,
  Edge,
  EvidenceBodyPreview,
  ExplorationNodePage,
  ExplorationNodeQuery,
  Finding,
  FindingAssetTree,
  FindingDeepenResponse,
  FindingGroupsPage,
  FindingQuery,
  FindingReportState,
  FindingRetest,
  FindingStats,
  FindingStatus,
  FindingsPage,
  FindingTraffic,
  FindingTrafficDetail,
  FrontierKey,
  IntentAsset,
  InterceptApprovalFilter,
  InterceptApprovalRow,
  InterceptDetail,
  InterceptPending,
  InterceptRule,
  JudgeConfig,
  JudgeUsage,
  LLMPoolStatus,
  LLMProfile,
  LLMRecordDetail,
  LLMRecordItem,
  LLMRetryOverride,
  LLMRetryPolicy,
  LLMTask,
  MCPServer,
  MCPTool,
  MissingSkill,
  ModelTokenStat,
  NotificationChannel,
  NotificationDelivery,
  NotificationFilter,
  NotificationMeta,
  PromptVar,
  PromptVersion,
  SessionTokenUsage,
  Settings,
  Severity,
  SharedBrowserAction,
  SharedBrowserInput,
  SharedBrowserStatus,
  SkillCall,
  SkillItem,
  SSProject,
  SSTask,
  Stats,
  TamperDryRunRequest,
  TamperDryRunResult,
  TamperHook,
  TamperHookInput,
  TamperHooksListResp,
  TamperHookVersion,
  Task,
  TaskArchive,
  TaskArchivePage,
  TaskAssetMutation,
  TaskAssetScopeMutation,
  TaskCategory,
  TaskConstraint,
  TaskCredential,
  TaskCredentialInput,
  TaskEgressGrant,
  TaskGoal,
  TaskLLMResolutions,
  TaskNode,
  TaskScopeRow,
  TaskTemplate,
  TokenTotal,
  TokenUsage,
  Tool,
  ToolStat,
  TrafficDetail,
  TrafficEvidenceRef,
  TrafficEvidenceRole,
  TrafficHARExportMeta,
  TrafficHARImportResult,
  TrafficHost,
  TrafficReplayRequest,
  TrafficReplayResult,
  TrafficResp,
  TrafficStreamDirection,
  TrafficStreamPage,
  UsageStats,
  WorkspaceFile,
  WorkspaceListing,
} from "@/lib/types";

// Combined file data per attachment upload; matches maxChatUpload in server/chatupload.go.
const MAX_CHAT_UPLOAD_BYTES = 512 * 1024 * 1024;

export { ApiError, ForbiddenError } from "@/lib/api-fetch";

export const TARGET_GATE_POSTURE_REFRESH_EVENT = "artex:target-gate-posture-refresh";

function changesTargetGatePosture(method: string | undefined, path: string): boolean {
  if (method === "POST" && path === "/tasks") return true;
  if (method === "PATCH" && /^\/tasks\/[^/]+$/.test(path)) return true;
  if (method === "DELETE" && /^\/tasks\/[^/]+$/.test(path)) return true;
  if (method === "PATCH" && /^\/tasks\/[^/]+\/goals\/[^/]+$/.test(path)) return true;
  if (method === "POST") {
    return (
      /^\/tasks\/[^/]+\/(?:control|goals)$/.test(path) ||
      /^\/tasks\/[^/]+\/intents\/(?:[^/]+\/rerun|rerun-blocked)$/.test(path) ||
      /^\/exploration\/findings\/[^/]+\/deepen$/.test(path)
    );
  }
  return false;
}

export async function http<T>(path: string, init?: RequestInit): Promise<T> {
  if (MOCK) {
    const result = await mockHandle<T>(init?.method ?? "GET", path, init?.body ?? null);
    if (typeof window !== "undefined" && changesTargetGatePosture(init?.method, path)) {
      window.dispatchEvent(new Event(TARGET_GATE_POSTURE_REFRESH_EVENT));
    }
    return result;
  }
  const r = await apiFetch(path, {
    ...init,
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.headers as Record<string, string> | undefined),
    },
  });
  if (!r.ok) {
    throw new ApiError(await errorMessage(r, `${init?.method ?? "GET"} ${path}: ${r.status}`), r.status);
  }
  // The global posture banner reads the committed state immediately after task
  // changes, including the target-gate switch supplied by the task UI.
  if (typeof window !== "undefined" && changesTargetGatePosture(init?.method, path)) {
    window.dispatchEvent(new Event(TARGET_GATE_POSTURE_REFRESH_EVENT));
  }
  if (r.status === 204) return undefined as T;
  return r.json();
}

// sseUrl builds a URL for Server-Sent Events streams.
//
// Production (static export / Docker): the Go backend serves the web UI *and* the
// SSE streams on the same port, so we default to a same-origin (relative) URL.
// This is what makes reverse-proxy deploys work: a page loaded from
// https://<domain>/ connects to https://<domain>/api/..., which the proxy forwards
// to the backend — no need to expose :8787 publicly. Hardcoding :8787 here used to
// break exactly that (https://<domain>:8787/... is unreachable when only 443 is open).
//
// Dev (next dev): SSE must NOT go through the Next.js `/api` rewrite — that proxy
// buffers the streamed response, so event frames never reach the browser (the
// EventSource opens but receives 0 messages). So in dev only we connect straight
// to the Go backend on :8787, whose CORS is open.
//
// Override either default with NEXT_PUBLIC_SSE_BASE (set it to "" to force same-origin).
// openSSE sends Authorization on both same-origin and direct development streams;
// a reusable session token never becomes part of the URL.
// mockReport returns a canned Markdown report for the demo.
function mockReport(_task?: string): string {
  return `# ARTEX Penetration Test Report — Acme Corp

## Overview
- Scope: acme.com (incl. www / admin / api / shop / vpn subdomains)
- Confirmed findings: 6 (High 3 · Medium 3 · Low 2)
- Engine mode: exploring

## Key findings
1. **[High] Default admin credentials** admin.acme.com admin/admin123 → full backend takeover.
2. **[High] SQL injection** www.acme.com/search?q= → can read the acme_prod database.
3. **[High] IDOR** api.acme.com/v1/orders?id= → can read other users' orders without authorization (incl. phone numbers/addresses).
4. **[Medium] Reflected XSS**, **exposed .git source**, **login without rate limiting**.

## Recommendations
- Enforce admin password changes + enable MFA and ban default credentials.
- Parameterize search endpoint queries and encode output.
- Add object-level authorization checks to the API (IDOR) and rotate to a strong JWT secret.

> (demo) This report is generated from mock data for UI demonstration only.`;
}

export function sseUrl(path: string): string {
  const base =
    process.env.NEXT_PUBLIC_SSE_BASE ??
    (process.env.NODE_ENV !== "production" && typeof window !== "undefined"
      ? `${window.location.protocol}//${window.location.hostname}:8787`
      : "");
  if (!base) {
    return path;
  }
  return `${base}${path}`;
}

export function openSSE(path: string): SSEStream {
  return new SSEStream(sseUrl(path), getToken, clearSession);
}

const get = <T>(p: string) => http<T>(p);
const post = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "POST", body: body ? JSON.stringify(body) : undefined });
const put = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "PUT", body: body ? JSON.stringify(body) : undefined });
const patch = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "PATCH", body: body ? JSON.stringify(body) : undefined });
const del = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "DELETE", body: body ? JSON.stringify(body) : undefined });

// Go serializes nil slices as JSON null — coerce to [].
const arr = <T>(x: T[] | null | undefined): T[] => x ?? [];
const tq = (task?: string, sep: "?" | "&" = "?") => (task ? `${sep}task=${encodeURIComponent(task)}` : "");
const taskQuery = (taskId?: string) => (taskId ? `?task_id=${encodeURIComponent(taskId)}` : "");

// findingFilterParams serializes the findings page filters into a query string. List /
// groups / asset tree / export all share this one copy; add new filters only here (the backend parses only this one too).
function findingFilterParams(q: Omit<FindingQuery, "page" | "pageSize">): URLSearchParams {
  const p = new URLSearchParams();
  if (q.severity && q.severity !== "all") p.set("severity", q.severity);
  if (q.status && q.status !== "all") p.set("status", q.status);
  if (q.reportState && q.reportState !== "all") p.set("report_state", q.reportState);
  if (q.verificationStatus && q.verificationStatus !== "all") p.set("verification_status", q.verificationStatus);
  if (q.vulnclass && q.vulnclass !== "all") p.set("vulnclass", q.vulnclass);
  if (q.task && q.task !== "all") p.set("task_id", q.task);
  if (q.query?.trim()) p.set("q", q.query.trim());
  if (q.sort) p.set("sort", q.sort);
  if (q.assetScope) p.set("asset_scope", q.assetScope);
  if (q.company) p.set("company", q.company);
  return p;
}

function interceptPageQuery(page: number, size: number, filter: InterceptApprovalFilter) {
  const query = new URLSearchParams({ page: String(page), size: String(size) });
  if (filter.status) query.set("status", filter.status);
  if (filter.decision_source) query.set("decision_source", filter.decision_source);
  if (filter.decided_by) query.set("decided_by", filter.decided_by);
  return query.toString();
}

// readBodyCapped reads a response body into chunks, or cancels it and returns
// null once it passes maxBytes: a body sent without Content-Length, or a file
// that grew after it was listed, is never loaded whole.
async function readBodyCapped(r: Response, maxBytes: number): Promise<Uint8Array<ArrayBuffer>[] | null> {
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  if (!r.body) return chunks;
  const reader = r.body.getReader();
  let total = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return chunks;
    total += value.byteLength;
    if (total > maxBytes) {
      await reader.cancel();
      return null;
    }
    chunks.push(value);
  }
}

// Task egress view: the allowlist the per-task proxy enforces and the recent decisions read from its
// audit file. Degraded reads stay 200 (empty entries, scope_error), so every field is optional at runtime.
export type TaskEgressEntry = {
  task_id: string;
  ts: string;
  host: string;
  port: number;
  resolved_ip: string;
  protocol: string;
  decision: string;
  bytes: number;
};

export type TaskEgressView = {
  sandbox_mode: string;
  domains: string[] | null;
  cidrs: string[] | null;
  allow_rule_count: number;
  scope_error: string;
  audit_written: boolean;
  audit_size: number;
  audit_mtime: string;
  entries: TaskEgressEntry[] | null;
  entries_truncated: boolean;
};

export const api = {
  previewLLMPolicy: (input: LLMPolicyInput) => post<LLMCachePolicy>("/llm/policy", input),
  // Backend application version (injected via ldflags at release, default "dev").
  // build.commit fills in the source revision for local builds, so the top bar
  // can show `dev (abc1234)` instead of a version that identifies nothing.
  // isolation: result of the startup agent isolation self-test; "degraded" shows a banner on every page.
  health: () =>
    get<{
      ok: boolean;
      service: string;
      version: string;
      build?: {
        version: string;
        commit?: string;
        go_version?: string;
        build_time?: string;
        modified?: boolean;
      };
      latest_version?: string;
      isolation?: { mode: "isolated" | "degraded"; reason?: string };
    }>("/health"),
  targetGatePosture: (signal?: AbortSignal) =>
    http<{
      ungated_unfinished_tasks: number;
      explicit_opt_out_tasks: number;
      turbo_unfinished_tasks?: number; // absent on an older backend; read as 0
      observed_at: string;
    }>("/target-gate/posture", { signal }),

  // ---- auth ----
  authStatus: () => get<{ initialized: boolean }>("/auth/status"),
  login: (username: string, password: string) => post<{ token: string }>("/auth/login", { username, password }),
  initPassword: (password: string, setupToken: string) =>
    post<{ token: string }>("/auth/init", { password, setup_token: setupToken }),
  changePassword: (oldPassword: string, newPassword: string) =>
    post<{ ok: boolean }>("/auth/change-password", { old_password: oldPassword, new_password: newPassword }),

  // ---- tasks ----
  tasks: (companyId: number | null = null) =>
    get<{ tasks: Task[]; active: string }>(`/tasks${companyId ? `?company=${companyId}` : ""}`).then((r) => ({
      tasks: arr(r.tasks),
      active: r.active ?? "",
    })),
  task: (id: string) => get<Task>(`/tasks/${encodeURIComponent(id)}`),
  createTask: (input: {
    name?: string;
    categoryId?: number;
    description: string;
    goal: string;
    llmProfileIds?: number[];
    llmRotate?: boolean;
    sourceTaskIds?: string[];
    companyIds?: number[];
    timeoutSeconds?: number;
    seedFirstIntent?: boolean;
    planHeartbeatSeconds?: number;
    coverageEnabled?: boolean;
    taskMode?: "goal" | "coverage";
    coverageProfile?: CoverageProfile;
    interceptRules?: AssetInterceptRuleInput[];
    credentials?: TaskCredentialInput[];
    targetGate?: boolean; // omitted = backend default (on for scoped tasks); false = explicit opt-out
    turbo?: boolean; // omitted = off
  }) =>
    post<Task>("/tasks", {
      name: input.name ?? "",
      category_id: input.categoryId ?? null,
      description: input.description,
      goal: input.goal,
      llm_profile_ids: input.llmProfileIds ?? [],
      llm_rotate: input.llmRotate ?? false,
      source_task_ids: input.sourceTaskIds ?? [],
      company_ids: input.companyIds ?? [],
      timeout_seconds: input.timeoutSeconds ?? 0,
      seed_first_intent: input.seedFirstIntent ?? false,
      plan_heartbeat_seconds: input.planHeartbeatSeconds ?? 0, // 0 = the backend normalizes to the default 600 (10min)
      coverage_enabled: input.coverageEnabled ?? true, // on by default; false disables the asset coverage feature
      task_mode: input.taskMode, // undefined is dropped by JSON.stringify: backend defaults to "goal"
      coverage_profile: input.taskMode === "coverage" ? input.coverageProfile : undefined,
      intercept_rules: input.interceptRules ?? [], // task-level asset interception rules
      credentials: input.credentials ?? [], // test accounts declared at creation; an empty password = the agent generates and records it (#3)
      target_gate: input.targetGate, // undefined is dropped by JSON.stringify: the backend then defaults it on for scoped tasks
      turbo: input.turbo, // undefined is dropped by JSON.stringify, so an untouched form sends the same payload as before
    }),
  taskCategories: () => get<{ categories: TaskCategory[] }>("/task-categories").then((r) => arr(r.categories)),
  updateTask: (id: string, input: { name?: string; pinned?: boolean }) => patch<Task>(`/tasks/${id}`, input),
  setTaskTargetGate: (id: string, targetGate: boolean) => patch<Task>(`/tasks/${id}`, { target_gate: targetGate }),
  setTaskTurbo: (id: string, turbo: boolean) => patch<Task>(`/tasks/${id}`, { turbo }),
  renameTask: (id: string, name: string) => patch<Task>(`/tasks/${id}`, { name }),
  pinTask: (id: string, pinned: boolean) => patch<Task>(`/tasks/${id}`, { pinned }),
  createTaskCategory: (name: string) => post<TaskCategory>("/task-categories", { name }),
  taskCredentials: (id: string) => get<TaskCredential[]>(`/tasks/${id}/credentials`).then((r) => arr(r)),
  addTaskCredential: (id: string, input: TaskCredentialInput) =>
    post<TaskCredential>(`/tasks/${id}/credentials`, input),
  deleteTaskCredential: (id: string, cid: number) => del(`/tasks/${id}/credentials/${cid}`),
  renameTaskCategory: (id: number, name: string) => patch<TaskCategory>(`/task-categories/${id}`, { name }),
  deleteTaskCategory: (id: number) => del<{ deleted: number }>(`/task-categories/${id}`),
  updateTaskCategory: (taskId: string, categoryId?: number) =>
    patch<Task>(`/tasks/${taskId}/category`, { category_id: categoryId ?? null }),
  // omitting categoryId / undefined = move out of the category (the backend receives null)
  updateTasksCategory: (taskIds: string[], categoryId?: number) =>
    post<{ items: BatchCategoryItem[]; category: TaskCategory | null }>("/tasks/category/batch", {
      task_ids: taskIds,
      category_id: categoryId ?? null,
    }),
  taskTemplates: () => get<{ templates: TaskTemplate[] }>("/task-templates").then((r) => arr(r.templates)),
  createTaskTemplate: (
    input: Pick<TaskTemplate, "name" | "description" | "goal" | "category_id" | "intercept_rules">,
  ) => post<TaskTemplate>("/task-templates", input),
  updateTaskTemplate: (
    id: number,
    input: Partial<Pick<TaskTemplate, "name" | "description" | "goal" | "category_id" | "intercept_rules">>,
  ) => patch<TaskTemplate>(`/task-templates/${id}`, input),
  deleteTaskTemplate: (id: number) => del<{ deleted: number }>(`/task-templates/${id}`),
  updateTaskLLMProfiles: (id: string, llmProfileIds: number[], activeLLMProfileId?: number, llmRotate?: boolean) =>
    put<{
      id: string;
      llm_profile_ids: number[];
      llm_rotate: boolean;
      active_llm_profile_id?: number;
      llm_failover_state: string;
      reopened_intents: number;
      switch_event?: Activity;
    }>(`/tasks/${id}/llm`, {
      llm_profile_ids: llmProfileIds,
      active_llm_profile_id: activeLLMProfileId ?? null,
      llm_rotate: llmRotate,
    }),
  deleteTask: (id: string, options: DeleteTaskOptions) => del<DeleteTaskResult>(`/tasks/${id}`, options),
  controlTask: (id: string, action: "pause" | "resume" | "resume_planning") =>
    post<{ id: string; paused: boolean; queued: boolean; status: string }>(`/tasks/${id}/control`, { action }),
  extendTask: (id: string, seconds: number) =>
    post<{
      id: string;
      added_seconds: number;
      timeout_seconds: number;
      deadline_at: number;
      remaining_seconds: number;
    }>(`/tasks/${id}/extend`, { seconds }),
  // ---- shared browser (Function → Browser) ----
  browserStatus: () => get<SharedBrowserStatus>("/browser/status").then((s) => ({ ...s, tabs: arr(s.tabs) })),
  browserStart: () => post<SharedBrowserStatus>("/browser/start"),
  browserControl: (action: SharedBrowserAction, target?: string) =>
    post<SharedBrowserStatus>("/browser/control", { action, target: target ?? "" }),
  browserInput: (events: SharedBrowserInput[]) => post<void>("/browser/input", { events }),
  controlTasksBatch: (taskIds: string[], action: "pause" | "resume") =>
    post<{ items: BatchControlItem[] }>("/tasks/control/batch", { task_ids: taskIds, action }),
  taskArchives: (input?: { page?: number; size?: number; q?: string; state?: string }) => {
    const query = new URLSearchParams();
    query.set("page", String(input?.page ?? 1));
    query.set("size", String(input?.size ?? 20));
    if (input?.q) query.set("q", input.q);
    if (input?.state) query.set("state", input.state);
    return get<TaskArchivePage>(`/task-archives?${query.toString()}`).then((response) => ({
      ...response,
      items: arr(response.items),
    }));
  },
  taskArchive: (id: number) => get<TaskArchive>(`/task-archives/${id}`),
  archiveTask: (id: string) => post<TaskArchive>(`/tasks/${id}/archive`),
  archiveTasks: (taskIds: string[]) =>
    post<{ items: ArchiveBatchItem[] }>("/tasks/archive/batch", { task_ids: taskIds }),
  restoreTaskArchive: (id: number) => post<TaskArchive>(`/task-archives/${id}/restore`),
  restoreTaskArchives: (archiveIds: number[]) =>
    post<{ items: ArchiveBatchItem[] }>("/task-archives/restore/batch", { archive_ids: archiveIds }),
  deleteTaskArchive: (id: number) => del<TaskArchive>(`/task-archives/${id}`),
  deleteTaskArchives: (archiveIds: number[]) =>
    post<{ items: ArchiveBatchItem[] }>("/task-archives/delete/batch", { archive_ids: archiveIds }),
  controlIntent: (
    taskId: string,
    intentId: string,
    action: "pause" | "resume" | "cancel",
    reason?: string,
    // cancel only: soft (default, soft delete, intent set to deleted + deletion reason recorded) | hard (real delete, cascades to exclusive descendants).
    mode?: "soft" | "hard",
  ) =>
    post<{
      id: number;
      state: "paused" | "open" | "deleted" | "";
      deleted?: { intents: number; facts: number; findings: number; activities: number };
    }>(`/tasks/${taskId}/intents/${intentId}/control`, { action, reason: reason ?? "", mode: mode ?? "soft" }),
  sendWorkerMessage: (taskId: string, intentId: string, message: string, requestId: string) =>
    post<{
      id: number;
      state: "running";
      accepted: true;
      request_id: string;
    }>(`/tasks/${taskId}/intents/${intentId}/messages`, { message, request_id: requestId }),
  taskLLMResolution: (id: string) => get<TaskLLMResolutions>(`/tasks/${id}/llm/resolution`),
  // Rerun an intent that did not succeed (blocked/exhausted/stopped): set back to open, and a worker re-claims and reruns it from scratch.
  rerunIntent: (taskId: string, intentId: string) =>
    post<{ id: string; reopened: number }>(`/tasks/${taskId}/intents/${intentId}/rerun`),
  // Batch-rerun every blocked intent of this task (one-click retry all when a single network/LLM outage blocked several).
  rerunBlocked: (taskId: string) => post<{ id: string; reopened: number }>(`/tasks/${taskId}/intents/rerun-blocked`),
  setActive: (id: string) => post<{ active: string }>("/active", { id }),
  // ---- stats ----
  stats: (task?: string) => get<Stats>(`/stats${tq(task)}`),
  // Asset test coverage (rough estimate, for reference): share of in-scope assets touched by facts + total/tested per type.
  taskCoverage: (id: string) =>
    get<{
      enabled: boolean; // whether the asset coverage feature is on; when false the other fields are zero values
      scope_rows: number;
      denominator: number;
      tested: number;
      pct: number | null;
      by_type: { type: string; total: number; tested: number }[];
      // coverage ledger (absent when the feature is off): gaps = open items; an unexamined class is never clean
      gaps?: { kind: string; surface?: string; risk_area: string; vector?: string }[];
      completeness?: { complete: boolean; state: string; caveat: string };
      frontier?: CoverageFrontierReport;
    }>(`/tasks/${id}/coverage`),
  // Asset coverage graph: every in-scope asset + root-domain/company nodes used for connection, with tested/in_scope.
  taskCoverageGraph: (id: string) => get<CoverageGraphData>(`/tasks/${id}/coverage-graph`),
  // Active-SLAM coverage frontier (coverage mode): state counts + top uncovered cells.
  taskCoverageFrontier: (id: string, limit = 50) =>
    get<CoverageFrontierReport>(`/tasks/${encodeURIComponent(id)}/coverage/frontier?limit=${limit}`),
  // Operator waiver for open coverage frontier cells (requires a non-empty reason).
  waiveTaskCoverageFrontier: (id: string, cells: FrontierKey[], reason: string) =>
    post<{ waived: number; frontier: CoverageFrontierReport }>(`/tasks/${encodeURIComponent(id)}/coverage/waive`, {
      cells,
      reason,
    }),
  // Global llm_usage aggregate (the dashboard's new token view): totals per profile + daily buckets.
  usageStats: (days = 365) => get<UsageStats>(`/tokens/usage?days=${days}`),
  // ---- Goal management (overview) ----
  // All goals of this task (text/vulnclass/state).
  taskGoals: (id: string) =>
    get<{ goals: TaskGoal[] | null }>(`/tasks/${id}/goals`).then((response) => ({ goals: arr(response.goals) })),
  // Manually add a goal: write it into the graph, notify the planner, revive the task.
  addGoal: (id: string, text: string, vulnclass?: string) =>
    post<TaskGoal>(`/tasks/${id}/goals`, { text, vulnclass: vulnclass ?? "" }),
  // Manually edit goal text (and vulnclass): notify the planner it changed "from old to new", revive the task.
  updateGoal: (id: string, goalId: string, text: string, vulnclass?: string) =>
    patch<TaskGoal>(`/tasks/${id}/goals/${goalId}`, { text, vulnclass: vulnclass ?? "" }),
  // Operator waiver: settle an OPEN goal as abandoned with a recorded reason (server refuses other states).
  waiveGoal: (id: string, goalId: string, reason: string) =>
    patch<TaskGoal>(`/tasks/${id}/goals/${goalId}`, { state: "abandoned", reason }),
  // Manually delete a goal (hard delete): notify the planner; deleting does not revive the task.
  deleteGoal: (id: string, goalId: string) => del<{ ok: boolean }>(`/tasks/${id}/goals/${goalId}`),

  // ---- Operation constraints management (overview) ----
  // All operation constraints of this task (allow/deny).
  taskConstraints: (id: string) =>
    get<{ constraints: TaskConstraint[] | null }>(`/tasks/${id}/constraints`).then((response) => ({
      constraints: arr(response.constraints),
    })),
  // Add a constraint (no planner notification; the next planning round reads it naturally).
  addConstraint: (id: string, text: string, kind: TaskConstraint["kind"]) =>
    post<TaskConstraint>(`/tasks/${id}/constraints`, { text, kind }),
  // Edit a constraint (text + allow/deny).
  updateConstraint: (id: string, constraintId: string, text: string, kind: TaskConstraint["kind"]) =>
    patch<TaskConstraint>(`/tasks/${id}/constraints/${constraintId}`, { text, kind }),
  // Delete a constraint.
  deleteConstraint: (id: string, constraintId: string) =>
    del<{ ok: boolean }>(`/tasks/${id}/constraints/${constraintId}`),

  // ---- Task-level asset interception/allow rules (overview) ----
  taskInterceptRules: (id: string) =>
    get<{ rules: AssetInterceptRule[] | null }>(`/tasks/${id}/intercept-rules`).then((r) => arr(r.rules)),
  createTaskInterceptRule: (id: string, rule: AssetInterceptRuleInput) =>
    post<AssetInterceptRule>(`/tasks/${id}/intercept-rules`, rule),
  updateTaskInterceptRule: (id: string, ruleId: number, rule: AssetInterceptRuleInput) =>
    put<AssetInterceptRule>(`/tasks/${id}/intercept-rules/${ruleId}`, rule),
  deleteTaskInterceptRule: (id: string, ruleId: number) =>
    del<{ deleted: boolean }>(`/tasks/${id}/intercept-rules/${ruleId}`),
  toggleTaskInterceptRule: (id: string, ruleId: number, enabled: boolean) =>
    post<{ ok: boolean; enabled: boolean }>(`/tasks/${id}/intercept-rules/${ruleId}/toggle`, { enabled }),

  // Test scope list of this task (including scopes inherited from source tasks).
  taskScope: (id: string) => get<{ scope: TaskScopeRow[]; egress: TaskEgressGrant[] }>(`/tasks/${id}/scope`),
  // Enforced sandbox egress allowlist + recent proxy decisions of this task (degraded reads stay 200).
  taskEgress: (id: string) => get<TaskEgressView>(`/tasks/${id}/egress`),
  // Manually add one test scope row (kind=company/root_domain/subdomain/ip/cidr).
  addTaskScope: (id: string, kind: string, value: string, reason?: string) =>
    post<TaskScopeRow>(`/tasks/${id}/scope`, { kind, value, reason }),
  // Delete one test scope row of this task.
  deleteTaskScope: (id: string, scopeId: number) => del<{ ok: boolean }>(`/tasks/${id}/scope/${scopeId}`),
  // Intents / facts / findings of an asset within this task (for the coverage graph node drawer).
  taskAssetRefs: (id: string, assetId: number) => get<CoverageAssetRefs>(`/tasks/${id}/asset-refs?asset_id=${assetId}`),

  // ---- workspace file manager (workDir) ----
  workspaceList: (path = "", signal?: AbortSignal) =>
    http<WorkspaceListing>(`/workspace/list?path=${encodeURIComponent(path)}`, { signal }),
  workspaceRead: (path: string, signal?: AbortSignal) =>
    http<WorkspaceFile>(`/workspace/read?path=${encodeURIComponent(path)}`, { signal }),
  workspaceWrite: (path: string, content: string) =>
    post<{ ok: boolean; path: string }>(`/workspace/write`, { path, content }),
  workspaceMkdir: (path: string) => post<{ ok: boolean; path: string }>(`/workspace/mkdir`, { path }),
  workspaceDelete: (path: string) => del<{ ok: boolean }>(`/workspace/delete?path=${encodeURIComponent(path)}`),
  workspaceUpload: async (dir: string, files: File[]) => {
    if (MOCK) return { uploaded: files.length };
    const fd = new FormData();
    for (const f of files) fd.append("file", f);
    const r = await apiFetch(`/workspace/upload?path=${encodeURIComponent(dir)}`, {
      method: "POST",
      body: fd,
    });
    if (!r.ok) throw new Error(t("Upload failed: {error}", { error: r.status }));
    return r.json() as Promise<{ uploaded: number }>;
  },
  workspaceDownload: async (path: string) => {
    let blob: Blob;
    if (MOCK) {
      blob = new Blob([`(demo) Sample download content of ${path}.`], { type: "text/plain" });
    } else {
      const r = await apiFetch(`/workspace/download?path=${encodeURIComponent(path)}`);
      if (!r.ok) throw new Error(t("Download failed: {error}", { error: r.status }));
      blob = await r.blob();
    }
    const objUrl = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = objUrl;
    a.download = path.split("/").pop() || "download";
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(objUrl);
  },
  // Loads a workspace image for the preview sheet, or null when it is larger
  // than maxBytes. The Blob takes `type` from the caller's image allow-list,
  // not the server's guess, so a file that really holds HTML never becomes a
  // same-origin page if its object URL is opened in a tab.
  workspaceImage: async (path: string, type: string, maxBytes: number, signal?: AbortSignal) => {
    if (MOCK) throw new Error(t("Binary file; online preview/editing is not supported."));
    const r = await apiFetch(`/workspace/download?path=${encodeURIComponent(path)}`, { signal });
    if (!r.ok) throw new Error(await errorMessage(r, t("Download failed: {error}", { error: r.status })));
    if (Number(r.headers.get("Content-Length")) > maxBytes) {
      await r.body?.cancel();
      return null;
    }
    const chunks = await readBodyCapped(r, maxBytes);
    return chunks && new Blob(chunks, { type });
  },
  // Loads up to the last maxBytes of a workspace file with a suffix Range
  // request on the download route, or null when the server sent more than
  // that (it ignored the range).
  workspaceTail: async (path: string, maxBytes: number, signal?: AbortSignal) => {
    if (MOCK) throw new Error(t("File too large for online preview/editing."));
    const r = await apiFetch(`/workspace/download?path=${encodeURIComponent(path)}`, {
      signal,
      headers: { Range: `bytes=-${maxBytes}` },
    });
    if (!r.ok) throw new Error(await errorMessage(r, t("Download failed: {error}", { error: r.status })));
    const chunks = await readBodyCapped(r, maxBytes);
    return chunks && new Uint8Array(await new Blob(chunks).arrayBuffer());
  },

  // ---- assets ----
  // Server-side paginated: pass limit/offset, get back the page + full match total.
  assets: (type = "", limit = 50, offset = 0, companyId: number | null = null) =>
    get<{ count: number; total: number; assets: Asset[] }>(
      `/assets?type=${type}&limit=${limit}&offset=${offset}${companyId ? `&company_id=${companyId}` : ""}`,
    ).then((r) => ({ assets: r?.assets ?? [], total: r?.total ?? r?.count ?? 0 })),
  searchAssets: (dsl: string, type = "", limit = 50, offset = 0, companyId: number | null = null) =>
    get<{ count: number; total: number; assets: Asset[] }>(
      `/assets?dsl=${encodeURIComponent(dsl)}${type ? `&type=${encodeURIComponent(type)}` : ""}&limit=${limit}&offset=${offset}${companyId ? `&company_id=${companyId}` : ""}`,
    ).then((r) => ({ assets: r?.assets ?? [], total: r?.total ?? r?.count ?? 0 })),
  assetCounts: (taskId = "") =>
    get<Record<string, number>>(`/assets/counts${taskId ? `?task_id=${encodeURIComponent(taskId)}` : ""}`),
  deleteAssets: (ids: number[]) =>
    http<{ deleted: number }>("/assets", { method: "DELETE", body: JSON.stringify({ ids }) }),
  // task-scoped view of the same endpoint — server-side paginated like `assets`
  taskAssets: (taskId: string, type = "", limit = 50, offset = 0) =>
    get<{ count: number; total: number; assets: Asset[] }>(
      `/assets?task_id=${encodeURIComponent(taskId)}&type=${encodeURIComponent(type)}&limit=${limit}&offset=${offset}`,
    ).then((r) => ({ assets: r?.assets ?? [], total: r?.total ?? r?.count ?? 0 })),
  // DSL search scoped to a task — the backend forces the task_id filter, so it
  // always stays within that task's assets (same DSL grammar as `searchAssets`).
  searchTaskAssets: (taskId: string, dsl: string, type = "", limit = 50, offset = 0) =>
    get<{ count: number; total: number; assets: Asset[] }>(
      `/assets?task_id=${encodeURIComponent(taskId)}&dsl=${encodeURIComponent(dsl)}&type=${encodeURIComponent(type)}&limit=${limit}&offset=${offset}`,
    ).then((r) => ({ assets: r?.assets ?? [], total: r?.total ?? r?.count ?? 0 })),
  attachTaskAssets: (taskId: string, assetIds: number[], sourceSummary: string) =>
    post<TaskAssetMutation>(`/tasks/${taskId}/assets`, {
      asset_ids: assetIds,
      source_summary: sourceSummary,
    }),
  registerTaskAssetScopes: (taskId: string, scope: CompanyScopeRule[]) =>
    post<TaskAssetScopeMutation>(`/tasks/${taskId}/assets`, { scope }),
  detachTaskAsset: (taskId: string, assetId: number) => del<{ detached: number }>(`/tasks/${taskId}/assets/${assetId}`),
  taskIntentAssets: (taskId: string) =>
    get<{ assets: IntentAsset[] }>(`/tasks/${taskId}/intent-assets`).then((r) => arr(r.assets)),

  // ---- companies (company + asset scope; the single source of ownership) ----
  companies: () => get<Company[]>("/companies").then(arr),
  createCompany: (name: string, scope: CompanyScopeRule[]) =>
    post<{ id: number; created: boolean; scope_added?: number; scope_invalid?: number; scope_errors?: string[] }>(
      "/companies",
      {
        name,
        scope,
      },
    ),
  addCompanyScope: (id: number, scope: CompanyScopeRule[], reason = "") =>
    post<CompanyScopeMutation>(`/companies/${id}/scope`, {
      scope,
      reason,
    }),
  updateCompanyScope: (id: number, scope: CompanyScopeRule[], reason = "") =>
    post<CompanyScopeMutation>(`/companies/${id}/scope`, {
      scope,
      reason,
      reset: true,
    }),
  deleteCompany: (id: number, deleteAssets = false) =>
    http<{ deleted: number; assets_deleted: number }>(`/companies/${id}`, {
      method: "DELETE",
      body: JSON.stringify({ delete_assets: deleteAssets }),
    }),

  // ---- exploration (per task) ----
  frontier: (task?: string) => get<TaskNode[]>(`/exploration/frontier${tq(task)}`).then(arr),
  findings: (task?: string, company?: string) => {
    const p = new URLSearchParams();
    if (task) p.set("task", task);
    if (company) p.set("company", company);
    const qs = p.toString();
    return get<Finding[]>(`/exploration/findings${qs ? `?${qs}` : ""}`).then(arr);
  },
  findingsPage: (q: FindingQuery) => {
    const p = findingFilterParams(q);
    p.set("page", String(q.page));
    p.set("limit", String(q.pageSize));
    return get<FindingsPage>(`/exploration/findings?${p.toString()}`);
  },
  findingGroups: (q: FindingQuery) => {
    const p = findingFilterParams(q);
    p.set("page", String(q.page));
    p.set("limit", String(q.pageSize));
    return get<FindingGroupsPage>(`/exploration/findings/groups?${p.toString()}`);
  },
  // findingAssetTree fetches the left-side tree of the "by asset" view: only assets with
  // findings and their ancestors, nodes carrying subtree aggregate counts. Not paginated — the tree is a navigation structure, fetched in one go.
  findingAssetTree: (q: Omit<FindingQuery, "page" | "pageSize">) =>
    get<FindingAssetTree>(`/exploration/findings/asset-tree?${findingFilterParams(q).toString()}`),
  findingStats: (company?: string) =>
    get<FindingStats>(`/exploration/findings/stats${company ? `?company=${encodeURIComponent(company)}` : ""}`),
  // exportFindings triggers the findings page export and downloads the file. scope=selected
  // sends ids (a finding_id list); scope=filtered sends the current filters (the FindingQuery filter fields); scope=all ignores filters.
  exportFindings: async (opts: {
    format: "md-single" | "md-zip" | "csv" | "json";
    scope: "filtered" | "all" | "selected";
    filters?: Omit<FindingQuery, "page" | "pageSize">;
    ids?: string[];
  }) => {
    const p = new URLSearchParams({ format: opts.format, scope: opts.scope });
    if (opts.scope === "selected") {
      p.set("ids", (opts.ids ?? []).join(","));
    } else if (opts.scope === "filtered" && opts.filters) {
      for (const [k, v] of findingFilterParams(opts.filters)) p.set(k, v);
    }
    const r = await apiFetch(`/exploration/findings/export?${p.toString()}`);
    if (!r.ok) throw new Error(t("Export failed: {error}", { error: r.status }));
    const blob = await r.blob();
    // Prefer the backend's Content-Disposition for the filename; fall back to a default name.
    const disp = r.headers.get("Content-Disposition") ?? "";
    const m = disp.match(/filename="?([^"]+)"?/);
    const filename = m?.[1] ?? `findings-export`;
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
  getFinding: (id: string, contextTaskId?: string) =>
    get<Finding>(
      `/exploration/findings/${id}${contextTaskId ? `?context_task=${encodeURIComponent(contextTaskId)}` : ""}`,
    ),
  findingTraffic: (id: string, contextTask?: string) =>
    get<FindingTraffic>(
      `/exploration/findings/${id}/traffic${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
    ),
  bindFindingTraffic: (id: string, traffic_refs: TrafficEvidenceRef[], contextTask?: string) =>
    post<FindingTraffic>(
      `/exploration/findings/${id}/traffic${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      { traffic_refs },
    ),
  editFindingTraffic: (
    id: string,
    bindingId: string,
    version: number,
    fields: { role: TrafficEvidenceRole; note: string },
    contextTask?: string,
  ) =>
    patch<FindingTraffic>(
      `/exploration/findings/${id}/traffic/${bindingId}${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      { version, ...fields },
    ),
  removeFindingTraffic: (id: string, bindingId: string, version: number, contextTask?: string) =>
    del<FindingTraffic>(
      `/exploration/findings/${id}/traffic/${bindingId}${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      { version },
    ),
  orderFindingTraffic: (id: string, binding_ids: string[], version: number, contextTask?: string) =>
    http<FindingTraffic>(
      `/exploration/findings/${id}/traffic/order${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      { method: "PUT", body: JSON.stringify({ binding_ids, version }) },
    ),
  findingTrafficDetail: (id: string, bindingId: string, contextTask?: string) =>
    get<FindingTrafficDetail>(
      `/exploration/findings/${id}/traffic/${bindingId}${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
    ),
  findingTrafficBody: (
    id: string,
    bindingId: string,
    side: "request" | "response",
    offset: number,
    contextTask?: string,
  ) =>
    get<EvidenceBodyPreview>(
      `/exploration/findings/${id}/traffic/${bindingId}/body?side=${side}&offset=${offset}${contextTask ? `&context_task=${encodeURIComponent(contextTask)}` : ""}`,
    ),
  downloadFindingTrafficBody: async (
    id: string,
    bindingId: string,
    side: "request" | "response",
    contextTask?: string,
  ) => {
    const response = await apiFetch(
      `/exploration/findings/${id}/traffic/${bindingId}/body?side=${side}&download=1${contextTask ? `&context_task=${encodeURIComponent(contextTask)}` : ""}`,
    );
    if (!response.ok) {
      const error = await response.json().catch(() => ({ error: t("Download failed") }));
      throw new Error(error.error ?? t("Download failed"));
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `evidence-${bindingId}-${side}.bin`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  },
  // Vulnerability lineage: the subgraph (nodes + edges) from the vulnerability node back to the task's initial node.
  findingLineage: (id: string) => get<{ nodes: TaskNode[]; edges: Edge[] }>(`/exploration/findings/${id}/lineage`),
  setFindingStatus: (id: string, status: FindingStatus) => patch<Finding>(`/exploration/findings/${id}`, { status }),
  setFindingReportState: (id: string, report_state: FindingReportState) =>
    patch<Finding>(`/exploration/findings/${id}`, { report_state }),
  // Bulk triage: one transaction server-side, with a per-id result. Unknown ids
  // come back as found=false instead of failing the whole batch.
  bulkSetFindingStatus: (ids: string[], status: FindingStatus) =>
    post<{ updated: number; missing: number; results: { id: number; found: boolean; changed: boolean }[] }>(
      "/exploration/findings/bulk-status",
      { ids: ids.map(Number), status },
    ),
  bulkSetFindingReportState: (ids: string[], report_state: FindingReportState) =>
    post<{ updated: number; missing: number; results: { id: number; found: boolean; changed: boolean }[] }>(
      "/exploration/findings/bulk-report-state",
      { ids: ids.map(Number), report_state },
    ),
  setFindingSeverity: (id: string, severity: Severity) => patch<Finding>(`/exploration/findings/${id}`, { severity }),
  // Save a vulnerability's name/class/severity in one call (inline edit in the findings list); only present fields are sent.
  updateFinding: (
    id: string,
    fields: {
      name?: string;
      vulnclass?: string;
      severity?: Severity;
      status?: FindingStatus;
      report_state?: FindingReportState;
    },
  ) => patch<Finding>(`/exploration/findings/${id}`, fields),
  // Delete a vulnerability: removes the findings record + the source exploration node (gone from the findings list, the task findings tab, and the exploration graph together).
  deleteFinding: (id: string) => del<{ deleted: boolean; id: number }>(`/exploration/findings/${id}`),
  findingRetests: (id: string) =>
    get<{ retests: FindingRetest[] }>(`/exploration/findings/${encodeURIComponent(id)}/retests`).then((r) =>
      arr(r.retests),
    ),
  activeFindingRetests: () =>
    get<{ retests: ActiveFindingRetest[] }>("/exploration/findings/retests/active").then((r) => arr(r.retests)),
  startFindingRetest: (id: string, notes: string) =>
    post<{ retest: FindingRetest; created: boolean }>(`/exploration/findings/${encodeURIComponent(id)}/retests`, {
      notes,
    }),
  deepenFinding: (id: string, description: string) =>
    post<FindingDeepenResponse>(`/exploration/findings/${id}/deepen`, { description }),
  intents: (task?: string) => get<TaskNode[]>(`/exploration/intents${tq(task)}`).then(arr),
  tokenStats: (task?: string) =>
    get<{ workers: TokenUsage[]; sessions: SessionTokenUsage[]; total: TokenTotal }>(
      `/exploration/tokens${tq(task)}`,
    ).then((r) => ({
      workers: arr(r.workers),
      sessions: arr(r.sessions),
      total: r.total,
    })),
  tokenDaily: (days = 30) => get<DailyTokenBucket[]>(`/tokens/daily?days=${days}`).then(arr),
  conversationTokens: () =>
    get<ConvTokenSummary[]>("/tokens/conversations")
      .then(arr)
      .catch(() => [] as ConvTokenSummary[]),
  explorationGraph: (task?: string) => get<{ nodes: TaskNode[]; edges: Edge[] }>(`/exploration/graph${tq(task)}`),
  // Broadcast board: exploration nodes paginated by creation order on the server (newest first by default).
  explorationNodes: (task: string, query: ExplorationNodeQuery = {}) => {
    const q = new URLSearchParams();
    if (task) q.set("task", task);
    q.set("page", String(query.page ?? 1));
    q.set("size", String(query.size ?? 20));
    if (query.kinds?.length) q.set("kind", query.kinds.join(","));
    if (query.states?.length) q.set("state", query.states.join(","));
    if (query.q?.trim()) q.set("q", query.q.trim());
    if (query.order === "asc") q.set("order", "asc");
    return get<ExplorationNodePage>(`/exploration/nodes?${q.toString()}`).then((r) => ({
      items: arr(r.items),
      total: r.total ?? 0,
      page: r.page ?? 1,
      size: r.size ?? query.size ?? 20,
      edges: arr(r.edges),
      refs: r.refs ?? {},
      assets: r.assets ?? {},
    }));
  },
  activity: (task?: string, opts?: { intent?: string; since?: number; limit?: number }) => {
    const q = new URLSearchParams();
    if (task) q.set("task", task);
    if (opts?.intent) q.set("intent", opts.intent);
    if (opts?.since) q.set("since", String(opts.since));
    if (opts?.limit) q.set("limit", String(opts.limit));
    return get<{ items: Activity[]; cursor: number }>(`/exploration/activity?${q.toString()}`).then((r) => ({
      items: arr(r.items),
      cursor: r.cursor ?? 0,
    }));
  },
  activityDetail: (id: number, task?: string) => get<{ detail: string }>(`/exploration/activity/${id}${tq(task)}`),
  // Reverse-paginated session history. session = "main" | "plan" | "intent:<id>".
  // before=0 → latest page; before=<id> → the older page ending before that id.
  // snapshotCursor is the TASK-level max id at query time — open the task SSE at
  // since=snapshotCursor so history (id≤cursor) and the live tail (id>cursor) meet
  // gap-free. hasMore = still-older steps exist (drives scroll-up loading).
  activityHistory: (task: string, session: string, before = 0, limit = 200) => {
    const q = new URLSearchParams({ session, limit: String(limit) });
    if (task) q.set("task", task);
    if (before > 0) q.set("before", String(before));
    return get<{ items: Activity[]; snapshot_cursor: number; earliest_cursor: number; has_more: boolean }>(
      `/exploration/activity/history?${q.toString()}`,
    ).then((r) => ({
      items: arr(r.items),
      snapshotCursor: r.snapshot_cursor ?? 0,
      earliestCursor: r.earliest_cursor ?? 0,
      hasMore: !!r.has_more,
    }));
  },
  // Paged worker (intent) session list — reaches past the legacy fixed 300 cap.
  // before=0 → newest page; before=<id> → older page. has_more = older intents exist.
  intentsPage: (task: string, before = 0, limit = 300) => {
    const q = new URLSearchParams({ limit: String(limit) });
    if (task) q.set("task", task);
    q.set("before", String(Math.max(before, 0)));
    q.set("page", "1"); // marker so the backend returns the paged {items,has_more} shape
    return get<{ items: TaskNode[]; has_more: boolean }>(`/exploration/intents?${q.toString()}`).then((r) => ({
      items: arr(r.items),
      hasMore: !!r.has_more,
    }));
  },

  // Main-agent conversation segments of a task. Each segment is a resettable session
  // (clean transcript/context) over the same task; `current` is the writable one.
  mainSessions: (task: string) =>
    get<{ sessions: { seq: number; created_at: string }[]; current: number }>(
      `/exploration/main-sessions${tq(task)}`,
    ).then((r) => ({ sessions: arr(r.sessions), current: r.current ?? 0 })),
  // Start a fresh main-agent session segment (does not touch the task's graph/assets/goal).
  newMainSession: (task: string) =>
    post<{ seq: number; created_at: string; current: number }>(`/exploration/main-session/new${tq(task)}`),

  // ---- traffic / audit / report / chat ----
  audit: (task?: string) => get<Audit>(`/audit${tq(task)}`),
  traffic: (
    page = 0,
    size = 100,
    host = "",
    method = "",
    q = "",
    opts: {
      body?: string;
      path?: string;
      status?: string;
      rewritten?: string;
      respMin?: string;
      respMax?: string;
      /** Inclusive RFC 3339 capture bounds. */
      since?: string;
      until?: string;
      sort?: string;
      order?: string;
      company?: number | null;
    } = {},
  ) =>
    get<TrafficResp>(
      `/traffic?page=${page}&size=${size}` +
        (host ? `&host=${encodeURIComponent(host)}` : "") +
        (method && method !== "all" ? `&method=${encodeURIComponent(method)}` : "") +
        (q ? `&q=${encodeURIComponent(q)}` : "") +
        (opts.body ? `&body=${encodeURIComponent(opts.body)}` : "") +
        (opts.path ? `&path=${encodeURIComponent(opts.path)}` : "") +
        (opts.status && opts.status !== "all" ? `&status=${encodeURIComponent(opts.status)}` : "") +
        (opts.rewritten && opts.rewritten !== "all" ? `&rewritten=${encodeURIComponent(opts.rewritten)}` : "") +
        (opts.respMin ? `&resp_min=${encodeURIComponent(opts.respMin)}` : "") +
        (opts.respMax ? `&resp_max=${encodeURIComponent(opts.respMax)}` : "") +
        (opts.since ? `&since=${encodeURIComponent(opts.since)}` : "") +
        (opts.until ? `&until=${encodeURIComponent(opts.until)}` : "") +
        (opts.sort ? `&sort=${encodeURIComponent(opts.sort)}` : "") +
        (opts.order ? `&order=${encodeURIComponent(opts.order)}` : "") +
        (opts.company ? `&company=${opts.company}` : ""),
    ),
  trafficExchange: (id: string) => get<TrafficDetail>(`/traffic/exchange?id=${encodeURIComponent(id)}`),
  // One page of a WebSocket/SSE exchange's messages, in order.
  trafficStream: (id: string, offset = 0, limit = 50, direction: TrafficStreamDirection = "") =>
    get<TrafficStreamPage>(
      `/traffic/stream?exchange=${encodeURIComponent(id)}&offset=${offset}&limit=${limit}${direction ? `&direction=${direction}` : ""}`,
    ),
  // Raw bytes of one stored blob (a full message payload or an oversized body).
  // The JSON-only `get` cannot carry binary, hence the direct fetch.
  trafficBlob: async (hash: string) => {
    if (MOCK) throw new Error(t("Blob download is not available in mock mode"));
    const r = await apiFetch(`/traffic/blob?hash=${encodeURIComponent(hash)}`);
    if (!r.ok) throw new Error(t("Blob download failed: {error}", { error: r.status }));
    return new Uint8Array(await r.arrayBuffer());
  },
  // Re-sends an edited request through the proxy (bypasses capture rewrite rules
  // unless req.apply_rules is true). Errors carry the HTTP status (ApiError):
  // 413 body too large, 502 proxy/upstream, 503 capture off, 504 timeout.
  trafficReplay: async (req: TrafficReplayRequest) => {
    if (MOCK) throw new Error(t("Replay is not available in mock mode"));
    return post<TrafficReplayResult>(`/traffic/replay`, {
      ...req,
      apply_rules: Boolean(req.apply_rules),
    });
  },
  // Runs the configured traffic retention sweep once and reports how many
  // exchanges were deleted. 400 when retention is disabled (0 days).
  trafficPrune: () => post<{ deleted: number }>(`/traffic/retention/run`, {}),
  // Imports a raw HAR 1.2 JSON document into the traffic store.
  trafficImportHAR: async (rawJSON: string): Promise<TrafficHARImportResult> => {
    if (MOCK) throw new Error(t("HAR import is not available in mock mode"));
    return http<TrafficHARImportResult>(`/traffic/import/har`, {
      method: "POST",
      body: rawJSON,
    });
  },
  // Exports filtered traffic as a HAR 1.2 file download and returns truncation metadata.
  trafficExportHAR: async (
    opts: {
      host?: string;
      method?: string;
      q?: string;
      body?: string;
      path?: string;
      status?: string;
      rewritten?: string;
      respMin?: string;
      respMax?: string;
      /** Inclusive RFC 3339 capture bounds. */
      since?: string;
      until?: string;
      company?: number | null;
    } = {},
  ): Promise<TrafficHARExportMeta> => {
    if (MOCK) throw new Error(t("HAR export is not available in mock mode"));
    const qs = new URLSearchParams();
    if (opts.host) qs.set("host", opts.host);
    if (opts.method && opts.method !== "all") qs.set("method", opts.method);
    if (opts.q) qs.set("q", opts.q);
    if (opts.body) qs.set("body", opts.body);
    if (opts.path) qs.set("path", opts.path);
    if (opts.status && opts.status !== "all") qs.set("status", opts.status);
    if (opts.rewritten && opts.rewritten !== "all") qs.set("rewritten", opts.rewritten);
    if (opts.respMin) qs.set("resp_min", opts.respMin);
    if (opts.respMax) qs.set("resp_max", opts.respMax);
    if (opts.since) qs.set("since", opts.since);
    if (opts.until) qs.set("until", opts.until);
    if (opts.company) qs.set("company", String(opts.company));
    const suffix = qs.toString();
    const r = await apiFetch(`/traffic/export/har${suffix ? `?${suffix}` : ""}`);
    if (!r.ok) {
      let msg = String(r.status);
      try {
        const payload = (await r.json()) as { error?: unknown };
        if (typeof payload.error === "string" && payload.error.trim()) msg = payload.error.trim();
      } catch {
        // Keep status fallback.
      }
      throw new ApiError(t("HAR export failed: {error}", { error: msg }), r.status);
    }
    const blob = await r.blob();
    const exported = Number(r.headers.get("X-ARTEX-HAR-Exported") ?? "0") || 0;
    const matched = Number(r.headers.get("X-ARTEX-HAR-Matched") ?? "0") || 0;
    const truncated = r.headers.get("X-ARTEX-HAR-Truncated") === "true";
    const truncatedReason = r.headers.get("X-ARTEX-HAR-Truncated-Reason") ?? undefined;
    const objectUrl = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = objectUrl;
    a.download = "artex-traffic.har";
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(objectUrl);
    return { exported, matched, truncated, truncatedReason };
  },
  trafficHosts: () => get<{ hosts: TrafficHost[] }>(`/traffic/hosts`),
  trafficDeleteHost: (host: string) => del<{ deleted: number }>(`/traffic?host=${encodeURIComponent(host)}`),
  trafficDeleteHosts: (hosts: string[]) => del<{ deleted: number }>(`/traffic/hosts`, { hosts }),
  // Purges every exchange and compacts the index; `reclaimed` is the bytes of
  // index handed back to the filesystem. Evidence bound to findings is kept.
  trafficDeleteAll: () => del<{ deleted: number; reclaimed: number }>(`/traffic/all`),

  // ---- capture-proxy constrained Go tampering hooks (P4.2, admin-only) ----
  trafficHooks: () => get<TamperHooksListResp>(`/traffic/hooks`),
  createTrafficHook: (body: TamperHookInput) => post<TamperHook>(`/traffic/hooks`, { ...body, enabled: false }),
  updateTrafficHook: (id: number, body: TamperHookInput) => put<TamperHook>(`/traffic/hooks/${id}`, body),
  deleteTrafficHook: (id: number) => del<{ deleted: boolean }>(`/traffic/hooks/${id}`),
  toggleTrafficHook: (id: number, enabled: boolean) => post<TamperHook>(`/traffic/hooks/${id}/toggle`, { enabled }),
  trafficHookVersions: (id: number) => get<{ versions: TamperHookVersion[] }>(`/traffic/hooks/${id}/versions`),
  rollbackTrafficHook: (id: number, version: number) => post<TamperHook>(`/traffic/hooks/${id}/rollback`, { version }),
  dryRunTrafficHook: (body: TamperDryRunRequest) => post<TamperDryRunResult>(`/traffic/hooks/dry-run`, body),

  // ---- app settings (runtime toggles) ----
  dnslogSettings: () =>
    get<{ enabled: boolean; server: string; domain: string; token_set: boolean }>(`/settings/dnslog`),
  setDNSLogSettings: (value: { enabled: boolean; server: string; domain: string; token?: string }) =>
    put<{ enabled: boolean; server: string; domain: string; token_set: boolean }>(`/settings/dnslog`, value),
  testDNSLog: () => post<{ ok: boolean }>(`/settings/dnslog/test`, {}),
  ssrfVerification: () => get<{ url: string }>(`/settings/ssrf-verification`),
  setSSRFVerification: (url: string) => put<{ url: string }>(`/settings/ssrf-verification`, { url }),
  settings: () => get<Settings>(`/settings`),
  setSettings: (patch: Partial<Settings>) => put<Settings>(`/settings`, patch),
  noiseStatus: () => get<import("@/lib/types").NoiseStatus>(`/settings/noise`),
  // Run a real "test" search with the given (or saved) config to verify it works.
  testWebSearch: (patch: {
    web_search_backend?: string;
    web_search_proxy?: string;
    brave_search_api_key?: string;
    tavily_search_api_key?: string;
    keenable_search_api_key?: string;
  }) => post<{ ok: boolean; error?: string; count?: number; backend?: string }>(`/settings/web-search/test`, patch),
  // Fetch a public endpoint through the given (or, when masked, the saved) global proxy. Saves nothing.
  testGlobalProxy: (global_proxy: string) =>
    post<{ ok: boolean; error?: string; latency_ms?: number; ip?: string }>(`/settings/global-proxy/test`, {
      global_proxy,
    }),

  // ---- Vulnerability IM push ----
  // Channels are multi-instance resources (several bots of the same kind, each with its own
  // filter rules), so they form their own group instead of the flat settings key/value store.
  notifyMeta: () => get<NotificationMeta>(`/notify/meta`),
  notifyChannels: () => get<{ channels: NotificationChannel[] }>(`/notify/channels`).then((r) => arr(r.channels)),
  notifyCreateChannel: (payload: {
    name: string;
    kind: string;
    enabled?: boolean;
    mode?: string;
    config: Record<string, unknown>;
    filter?: NotificationFilter;
    rate_per_min?: number;
  }) => post<{ id: number }>(`/notify/channels`, payload),
  // PATCH semantics: submit only the fields to change. Passing a masked config value back as-is means "keep the current value".
  notifyUpdateChannel: (
    id: number,
    payload: {
      name?: string;
      kind?: string;
      enabled?: boolean;
      mode?: string;
      config?: Record<string, unknown>;
      filter?: NotificationFilter;
      rate_per_min?: number;
    },
  ) => patch<{ id: number }>(`/notify/channels/${id}`, payload),
  notifyDeleteChannel: (id: number) => del<{ ok: boolean }>(`/notify/channels/${id}`),
  // Send a test message synchronously; on failure the backend returns the channel's raw error for configuration troubleshooting.
  notifyTestChannel: (id: number) => post<{ ok: boolean; latency_ms: number }>(`/notify/channels/${id}/test`),
  notifyDeliveries: (q: { channelId?: number; state?: string; page?: number; pageSize?: number } = {}) => {
    const p = new URLSearchParams();
    if (q.channelId) p.set("channel_id", String(q.channelId));
    if (q.state) p.set("state", q.state);
    p.set("page", String(q.page ?? 1));
    p.set("page_size", String(q.pageSize ?? 50));
    return get<{ deliveries: NotificationDelivery[]; total: number; page: number; page_size: number }>(
      `/notify/deliveries?${p.toString()}`,
    ).then((r) => ({ ...r, deliveries: arr(r.deliveries) }));
  },
  notifyRetryDelivery: (id: number) => post<{ ok: boolean }>(`/notify/deliveries/${id}/retry`),

  // ---- Inbound chat bridge ----
  // One bridge per chat app kind. PUT semantics: omitted fields keep their stored value, and a masked
  // config value sent back as-is keeps the stored secret.
  chatBridges: () => get<ChatBridge[]>(`/chat-bridges`).then(arr),
  chatBridgeSave: (
    kind: string,
    payload: {
      enabled?: boolean;
      config?: Record<string, unknown>;
      allowed_chats?: string[];
      allowed_users?: string[];
      share_text?: boolean;
    },
  ) => put<ChatBridge>(`/chat-bridges/${encodeURIComponent(kind)}`, payload),
  // Asks the chat app which bot the stored token belongs to; sends no message.
  chatBridgeTest: (kind: string) =>
    post<{ ok: boolean; bot: ChatBridgeIdentity; latency_ms: number }>(
      `/chat-bridges/${encodeURIComponent(kind)}/test`,
    ),
  report: async (task?: string) => {
    if (MOCK) return mockReport(task);
    const r = await apiFetch(`/report${tq(task)}`);
    if (!r.ok) throw new Error(t("Report failed: {error}", { error: r.status }));
    return r.text();
  },
  chatMentions: (kind: string, query: string, signal?: AbortSignal, cursor = "") =>
    http<{ items: ChatMention[]; next_cursor?: string }>(
      `/chat/mentions?${new URLSearchParams({ kind, q: query, cursor })}`,
      { signal },
    ),
  chat: (message: string, task?: string, attachments?: ChatAttachment[], seg?: number) =>
    post<{ reply: string; mode: string }>(`/chat${tq(task)}`, { message, attachments, seg }),
  chatStatus: (taskId: string) => get<{ running: boolean }>(`/tasks/${taskId}/chat/status`),
  // Option 1, file upload: lands in the session/task working directory uploads/, returning a relative path the agent can Read.
  chatUpload: async (scope: "task" | "session" | "staging", id: string, files: File[]) => {
    const totalSize = files.reduce((total, file) => total + file.size, 0);
    if (totalSize > MAX_CHAT_UPLOAD_BYTES) {
      throw new Error(t("Files exceed the 512 MiB upload limit (combined size)."));
    }
    if (MOCK)
      return {
        attachments: files.map((f) => ({
          name: f.name,
          path: `uploads/${f.name}`,
          size: f.size,
          abs: `/mock/${f.name}`,
        })),
      };
    const fd = new FormData();
    for (const f of files) fd.append("file", f);
    const r = await apiFetch(`/chat/upload?scope=${scope}&id=${encodeURIComponent(id)}`, {
      method: "POST",
      body: fd,
    });
    if (!r.ok) throw new Error(t("Upload failed: {error}", { error: `${r.status} ${await r.text()}` }));
    return r.json() as Promise<{ attachments: ChatAttachment[] }>;
  },
  stopChat: (taskId: string) => post<{ status: string }>(`/tasks/${taskId}/chat/stop`, {}),
  gc: (ttl = 86400) => post<{ removed: number }>(`/gc?ttl=${ttl}`, {}),

  // ---- LLM ----
  getLLM: () =>
    get<{
      configured: boolean;
      provider: string;
      model: string;
      base_url: string;
      proxy?: string;
      key_set: boolean;
      rate_per_second?: number;
      rate_per_minute?: number;
      context_window_k?: number;
      thinking_type?: string;
      reasoning_effort?: string;
    }>("/llm"),
  setLLM: (
    provider: string,
    model: string,
    base_url: string,
    api_key: string,
    rate_per_second = 0,
    rate_per_minute = 0,
    proxy = "",
    context_window_k = 0,
  ) => post("/llm", { provider, model, base_url, proxy, api_key, rate_per_second, rate_per_minute, context_window_k }),
  testLLM: (
    provider: string,
    model: string,
    base_url: string,
    api_key: string,
    proxy = "",
    thinking_type = "",
    reasoning_effort = "",
    profile_id?: number,
    streaming = true, // test with the profile's real streaming mode so "streaming works, non-streaming does not" never leaks into conversations
    session_header_key?: string, // omitted keeps the saved setting; explicit empty disables a legacy custom header
    user_agent = "", // non-empty = the test overrides the User-Agent header with this value
    custom_headers = "",
    max_tokens_field?: string, // ""=max_tokens | "max_completion_tokens"; omitted = the stored profile's choice
    affinity?: Pick<LLMProfile, "session_header_mode" | "session_recovery_mode" | "prompt_cache_key_mode">,
    extra_body?: string, // JSON object merged into OpenAI Responses requests; omitted = use the stored profile's value
  ) =>
    // reply = the model's actual reply (truncated); the backend marks a profile that replies with nothing as failed
    post<{
      ok: boolean;
      error?: string;
      latency_ms?: number;
      model?: string;
      reply?: string;
      policy?: { platform: string; session_header: string; prompt_cache_key: boolean; recover_session: boolean };
    }>("/llm/test", {
      provider,
      model,
      base_url,
      proxy,
      api_key,
      thinking_type,
      reasoning_effort,
      profile_id,
      streaming,
      session_header_key,
      user_agent,
      custom_headers,
      max_tokens_field,
      ...affinity,
      extra_body,
    }),
  llmProfiles: () => get<{ profiles: LLMProfile[] }>("/llm/profiles").then((r) => arr(r.profiles)),
  saveLLMProfile: (p: {
    id?: number; // omit/0 = create; set = update that profile
    name: string;
    format: string;
    model: string;
    base_url?: string;
    proxy?: string;
    api_key?: string; // blank on update keeps the existing key
    rate_per_second?: number;
    rate_per_minute?: number;
    context_window_k?: number;
    // Cost ledger, EUR per 1M tokens; 0 = unset. Sent on every save, which rewrites all four.
    price_input_per_m?: number;
    price_output_per_m?: number;
    price_cache_read_per_m?: number;
    price_cache_write_per_m?: number;
    thinking_type?: string; // ""(not sent)|"disabled"|"enabled"
    reasoning_effort?: string; // ""(not sent)|"low"|"medium"|"high"|"xhigh"|"max"
    priority?: number; // pool order position; higher is used first
    pool_exclude?: boolean; // true = not a failover target
    streaming?: boolean; // true (default) = streaming | false = non-streaming
    max_tokens?: number; // output cap per reply; 0 = not sent, the server default decides
    max_tokens_field?: string; // ""=max_tokens (default) | "max_completion_tokens" (openai format only)
    extra_body?: string; // JSON object merged into top-level OpenAI Responses requests
    session_header_mode?: LLMProfile["session_header_mode"];
    session_recovery_mode?: LLMProfile["session_recovery_mode"];
    prompt_cache_key_mode?: LLMProfile["prompt_cache_key_mode"];
    session_header_key?: string; // custom name; mode selects automatic/custom/off, legacy explicit empty disables
    user_agent?: string; // non-empty = override the User-Agent header on every request; "" = keep the default UA
    custom_headers?: string; // static Bedrock gateway headers; values are write-only
    clear_custom_headers?: boolean;
    retry?: LLMRetryOverride; // this profile's retry override; all zeros = follow the global retry policy
  }) => post<{ id: number }>("/llm/profiles", p),
  deleteLLMProfile: (id: string) => del<{ deleted: number }>(`/llm/profiles/${id}`),
  activateLLMProfile: (id: string) => post<{ ok: boolean }>("/llm/profiles/active", { id: Number(id) }),
  // The pool chain's actual order + each profile's breaker state.
  llmPool: () => get<LLMPoolStatus>("/llm/pool"),
  // Clear the breaker so the next call retries this profile immediately; no id = clear all.
  resetLLMPool: (id?: string) => post<LLMPoolStatus>("/llm/pool/reset", { id: id ? Number(id) : 0 }),
  // Global retry policy (count + interval for each of the five layers). All zeros = built-in defaults everywhere.
  llmRetryPolicy: () => get<LLMRetryPolicy>("/llm/retry-policy"),
  saveLLMRetryPolicy: (p: LLMRetryPolicy) => post<LLMRetryPolicy>("/llm/retry-policy", p),
  fetchLLMModels: (provider: string, base_url: string, api_key: string, proxy = "", profile_id?: number) =>
    post<{ ok: boolean; error?: string; models?: string[] }>("/llm/models", {
      provider,
      base_url,
      api_key,
      proxy,
      profile_id,
    }),

  // ---- agents ----
  agents: () => get<{ agents: Agent[] }>("/agents").then((r) => arr(r.agents)),
  getAgent: (key: string) => get<AgentDetail>(`/agents/${key}`),
  createAgent: (key: string, name: string, description = "") => post<Agent>("/agents", { key, name, description }),
  updateAgent: (key: string, name: string, description = "") =>
    patch<{ ok: boolean }>(`/agents/${key}`, { name, description }),
  deleteAgent: (key: string) => del<{ deleted: string }>(`/agents/${key}`),

  // ---- conversations (chat page) ----
  conversations: () => get<{ conversations: Conversation[] }>("/conversations").then((r) => arr(r.conversations)),
  createConversation: (agent_key: string, title = "", llm_profile_id?: number | null) =>
    post<Conversation>("/conversations", { agent_key, title, llm_profile_id: llm_profile_id ?? null }),
  updateConversation: (id: number, input: { title?: string; pinned?: boolean }) =>
    patch<Conversation>(`/conversations/${id}`, input),
  renameConversation: (id: number, title: string) => patch<Conversation>(`/conversations/${id}`, { title }),
  pinConversation: (id: number, pinned: boolean) => patch<Conversation>(`/conversations/${id}`, { pinned }),
  updateConversationProfile: (id: number, llm_profile_id: number | null) =>
    patch<{ ok: boolean }>(`/conversations/${id}/profile`, { llm_profile_id }),
  deleteConversation: (id: number) => del<{ deleted: number }>(`/conversations/${id}`),
  deleteConversations: (ids: number[]) =>
    post<{ items: { id: number; ok: boolean; error?: string }[] }>("/conversations/delete/batch", { ids }),
  // Incremental tail: steps after `since` (id ASC) — live poll + post-send fetch.
  conversationMessages: (id: number, since = 0) =>
    get<{ items: Activity[]; cursor: number; running: boolean }>(`/conversations/${id}/messages?since=${since}`).then(
      (r) => ({ items: arr(r.items), cursor: r.cursor ?? 0, running: !!r.running }),
    ),
  // Reverse pagination: the latest `limit` steps (before=0) or the page of older
  // steps ending before id `before`. hasMore = still-older steps exist.
  conversationHistory: (id: number, before = 0, limit = 200) => {
    const q = new URLSearchParams({ limit: String(limit) });
    if (before > 0) q.set("before", String(before));
    return get<{ items: Activity[]; cursor: number; running: boolean; hasMore: boolean }>(
      `/conversations/${id}/messages?${q.toString()}`,
    ).then((r) => ({ items: arr(r.items), cursor: r.cursor ?? 0, running: !!r.running, hasMore: !!r.hasMore }));
  },
  conversationMsgDetail: (id: number, seq: number) =>
    get<{ detail: string }>(`/conversations/${id}/messages/${seq}`).then((r) => r.detail ?? ""),
  sendConversationMessage: (id: number, message: string, attachments?: ChatAttachment[]) =>
    post<{ status: string }>(`/conversations/${id}/messages`, { message, attachments }),
  stopConversation: (id: number) => post<{ status: string }>(`/conversations/${id}/stop`, {}),
  saveAgentPrompt: (key: string, template: string, note = "") =>
    put<{ version: number }>(`/agents/${key}/prompt`, { template, note }),
  resetAgentPrompt: (key: string) => post<{ version: number }>(`/agents/${key}/prompt/reset`, {}),
  // Wrap-up prompt (the settlement prompt for timeout/step exhaustion); an empty prompt
  // clears the override and uses the built-in default; omitting max_turns leaves it untouched, passing 0 uses the built-in default turn count
  saveAgentWrapup: (key: string, prompt: string, maxTurns?: number) =>
    put<{ ok: boolean }>(`/agents/${key}/wrapup`, { prompt, max_turns: maxTurns }),
  resetAgentWrapup: (key: string) =>
    post<{ ok: boolean; wrapup_default: string; wrapup_max_turns_default: number }>(`/agents/${key}/wrapup/reset`, {}),
  // Task-level timeout wrap-up prompt (worker/planner only); an empty prompt clears the override and uses the built-in default
  saveAgentTaskTimeoutWrapup: (key: string, prompt: string, maxTurns?: number) =>
    put<{ ok: boolean }>(`/agents/${key}/wrapup/task-timeout`, { prompt, max_turns: maxTurns }),
  resetAgentTaskTimeoutWrapup: (key: string) =>
    post<{ ok: boolean; task_timeout_wrapup_default: string; task_timeout_wrapup_max_turns_default: number }>(
      `/agents/${key}/wrapup/task-timeout/reset`,
      {},
    ),
  // P3 triggers (custom agents only)
  agentTriggers: (key: string) =>
    get<{ triggers: AgentTrigger[] }>(`/agents/${key}/triggers`).then((r) => arr(r.triggers)),
  createTrigger: (key: string, t: Omit<AgentTrigger, "id" | "agent_key" | "last_fire">) =>
    post<AgentTrigger>(`/agents/${key}/triggers`, t),
  updateTrigger: (id: number, t: Omit<AgentTrigger, "id" | "agent_key" | "last_fire">) =>
    patch<{ ok: boolean }>(`/triggers/${id}`, t),
  deleteTrigger: (id: number) => del<{ deleted: number }>(`/triggers/${id}`),
  saveAgentConfig: (
    key: string,
    patch: {
      llm_profile_id?: number | null; // number = bound; null = unbound (follow task/global); omitted = untouched
      max_turns?: number;
      run_seconds?: number;
      web_search?: boolean;
      interactive_shell?: boolean;
      trigger_run_mode?: "serial" | "parallel";
      trigger_merge_mode?: "by_task" | "all" | "none";
      trigger_max_parallel?: number;
    },
  ) => put<{ ok: boolean }>(`/agents/${key}/config`, patch),
  agentPromptVersions: (key: string) =>
    get<{ versions: PromptVersion[] }>(`/agents/${key}/prompts`).then((r) => arr(r.versions)),
  agentVariables: (key: string) =>
    get<{ variables: PromptVar[] }>(`/agents/${key}/variables`).then((r) => arr(r.variables)),
  previewAgentPrompt: (key: string, template: string, sample?: Record<string, string>) =>
    post<{ rendered: string; error?: string }>(`/agents/${key}/prompt/preview`, { template, sample }),
  getAgentVisibility: (key: string) => get<{ mcp: number[]; skill: string[] }>(`/agents/${key}/visibility`),
  setAgentVisibility: (key: string, mcp: number[], skill: string[]) =>
    put<{ ok: boolean }>(`/agents/${key}/visibility`, { mcp, skill }),

  // ---- tools (built-in tool catalog) ----
  tools: () => get<{ tools: Tool[] }>("/tools").then((r) => arr(r.tools)),
  saveTool: (key: string, patch: Pick<Tool, "description" | "schema" | "agents" | "enabled">) =>
    put<{ ok: boolean }>(`/tools/${key}`, patch),
  resetTool: (key: string) => post<{ ok: boolean }>(`/tools/${key}/reset`, {}),
  // custom tools
  createCustomTool: (
    t: Pick<Tool, "key" | "description" | "schema" | "agents" | "enabled" | "kind" | "exec" | "deferred">,
  ) => post<{ key: string }>("/tools/custom", t),
  updateCustomTool: (
    key: string,
    t: Pick<Tool, "description" | "schema" | "agents" | "enabled" | "kind" | "exec" | "deferred">,
  ) => put<{ ok: boolean }>(`/tools/custom/${key}`, t),
  deleteCustomTool: (key: string) => del<{ deleted: string }>(`/tools/custom/${key}`),
  testCustomTool: (body: {
    key?: string;
    kind: string;
    exec: Record<string, unknown>;
    params: Record<string, unknown>;
  }) => post<{ output: string; is_error: boolean }>("/tools/custom/test", body),
  detectPython: () => post<{ python_interpreter: string }>("/settings/python/detect", {}),

  // ---- mcp ----
  mcpServers: () => get<{ servers: MCPServer[] }>("/mcp").then((r) => arr(r.servers)),
  saveMcpServer: (m: Partial<MCPServer>) => post<{ id: number }>("/mcp", m),
  deleteMcpServer: (id: number) => del<{ deleted: number }>(`/mcp/${id}`),
  mcpTools: (id: number) => get<{ tools: MCPTool[] }>(`/mcp/${id}/tools`).then((r) => arr(r.tools)),
  refreshMcpServer: (id: number) => post<{ tools: MCPTool[] }>(`/mcp/${id}/refresh`, {}).then((r) => arr(r.tools)),

  // ---- asset sync (ScopeSentry data source) ----
  ssStatus: () =>
    get<{ exists: boolean; configured: boolean; enabled: boolean; reachable: boolean; url?: string; tools: string[] }>(
      "/sync/scopesentry/status",
    ),
  ssDatasource: (body: { url?: string; api_key?: string }) =>
    post<{ id: number; enabled: boolean }>("/sync/scopesentry/datasource", body),
  ssProjects: (page = 1, size = 50, search = "") =>
    get<{ projects: SSProject[]; tag: Record<string, number> }>(
      `/sync/scopesentry/projects?page=${page}&size=${size}${search ? `&search=${encodeURIComponent(search)}` : ""}`,
    ).then((r) => ({ projects: arr(r.projects), tag: r.tag ?? {} })),
  ssTasks: (page = 1, size = 50, search = "") =>
    get<{ tasks: SSTask[] }>(
      `/sync/scopesentry/tasks?page=${page}&size=${size}${search ? `&search=${encodeURIComponent(search)}` : ""}`,
    ).then((r) => arr(r.tasks)),
  ssSync: (body: {
    dimension: "project" | "task";
    targets: string[];
    asset_types: string[];
    create_company?: boolean;
    page_size?: number;
  }) =>
    post<{
      synced: Record<string, number>;
      companies: string[] | null;
      warnings: string[] | null;
      errors: string[] | null;
    }>("/sync/scopesentry/sync", body),

  // ---- skills (file system) ----
  skills: () => get<{ skills: SkillItem[] }>("/skills").then((r) => arr(r.skills)),
  createSkill: (s: {
    name: string;
    description: string;
    license?: string;
    compatibility?: string;
    mcps?: string[];
    instructions?: string;
  }) => post<{ name: string }>("/skills", s),
  // uploadSkill installs a skill from a .zip (multipart). Surfaces the backend
  // error text (e.g. already exists / missing SKILL.md) so the UI can show a precise message.
  uploadSkill: async (file: File, overwrite = false): Promise<{ name: string; files: number }> => {
    if (MOCK) return { name: file.name.replace(/\.zip$/i, ""), files: 1 };
    const fd = new FormData();
    fd.append("file", file);
    const r = await apiFetch(`/skills/upload${overwrite ? "?overwrite=true" : ""}`, {
      method: "POST",
      body: fd,
    });
    const body = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(body?.error || t("Upload failed ({status})", { status: r.status }));
    return body;
  },
  deleteSkill: (name: string) => del<{ deleted: string }>(`/skills/${name}`),
  updateSkillMeta: (
    name: string,
    meta: { mcps?: string[]; description?: string; license?: string; compatibility?: string },
  ) => put<{ ok: boolean }>(`/skills/${name}/meta`, meta),
  createSkillDir: (skill: string, path: string) => post<{ dir: string }>(`/skills/${skill}/dirs`, { path }),
  skillFiles: (name: string) => get<{ files: string[] }>(`/skills/${name}/files`).then((r) => r.files),
  readSkillFile: (name: string, file: string) =>
    get<{ content: string; file: string }>(`/skills/${name}/files/${file}`).then((r) => r.content),
  writeSkillFile: (name: string, file: string, content: string) =>
    put<{ ok: boolean }>(`/skills/${name}/files/${file}`, { content }),
  deleteSkillPath: (skill: string, path: string) => del<{ deleted: string }>(`/skills/${skill}/files/${path}`),
  skillUsage: (name: string, limit = 50) =>
    get<{ calls: SkillCall[] }>(`/skills/${name}/usage?limit=${limit}`).then((r) => arr(r.calls)),
  missingSkills: (limit = 20) =>
    get<{ missing: MissingSkill[] }>(`/skills/missing?limit=${limit}`).then((r) => arr(r.missing)),

  // ---- visibility (MCP resource side) ---- (agent ids are strings per spec)
  resourceVisibility: (kind: string, id: number) =>
    get<{ agents: string[] }>(`/visibility/${kind}/${id}`).then((r) => arr(r.agents)),
  toggleVisibility: (agentId: string, kind: string, resourceId: number, visible: boolean) =>
    post<{ ok: boolean }>("/visibility/toggle", { agent_id: agentId, kind, resource_id: resourceId, visible }),

  // ---- visibility (Skill, by name) ----
  skillVisibility: (name: string) => get<{ agents: string[] }>(`/visibility/skill/${name}`).then((r) => arr(r.agents)),
  toggleSkillVisibility: (agentId: string, skillName: string, visible: boolean) =>
    post<{ ok: boolean }>("/visibility/skill/toggle", { agent_id: agentId, skill_name: skillName, visible }),

  // ---- intercept rules ----
  interceptRules: () => get<{ rules: InterceptRule[] }>("/intercept/rules").then((r) => arr(r.rules)),
  createInterceptRule: (rule: Omit<InterceptRule, "id" | "created_at" | "updated_at">) =>
    post<InterceptRule>("/intercept/rules", rule),
  updateInterceptRule: (id: number, rule: Omit<InterceptRule, "id" | "created_at" | "updated_at">) =>
    put<InterceptRule>(`/intercept/rules/${id}`, rule),
  deleteInterceptRule: (id: number) => del<{ deleted: number }>(`/intercept/rules/${id}`),
  toggleInterceptRule: (id: number, enabled: boolean) =>
    post<{ ok: boolean; enabled: boolean }>(`/intercept/rules/${id}/toggle`, { enabled }),

  // ---- asset intercept rules (asset interception: global blocklist) ----
  assetInterceptRules: () => get<{ rules: AssetInterceptRule[] }>("/asset-intercept/rules").then((r) => arr(r.rules)),
  createAssetInterceptRule: (rule: Pick<AssetInterceptRule, "enabled" | "kind" | "pattern" | "note">) =>
    post<AssetInterceptRule>("/asset-intercept/rules", rule),
  updateAssetInterceptRule: (id: number, rule: Pick<AssetInterceptRule, "enabled" | "kind" | "pattern" | "note">) =>
    put<AssetInterceptRule>(`/asset-intercept/rules/${id}`, rule),
  deleteAssetInterceptRule: (id: number) => del<{ deleted: number }>(`/asset-intercept/rules/${id}`),
  toggleAssetInterceptRule: (id: number, enabled: boolean) =>
    post<{ ok: boolean; enabled: boolean }>(`/asset-intercept/rules/${id}/toggle`, { enabled }),

  // ---- intercept pending (ask) ----
  interceptPending: () => get<{ pending: InterceptPending[] }>("/intercept/pending").then((r) => arr(r.pending)),
  interceptGetOne: (id: number) => get<InterceptPending>(`/intercept/pending/${id}`),
  interceptDecide: (id: number, decision: "allowed" | "denied") =>
    post<{ ok: boolean }>(`/intercept/pending/${id}/decide`, { decision }),
  // 200 even on partial failure: each id carries its own ok/error.
  interceptBatchDecide: (ids: number[], decision: "allowed" | "denied") =>
    post<import("@/lib/types").InterceptBatchDecideResult>("/intercept/pending/batch-decide", { ids, decision }),
  // No body: the server derives the rule from the stored request, which stays pending.
  interceptAlwaysAllow: (id: number) =>
    post<{ rule: InterceptRule; created: boolean }>(`/intercept/pending/${id}/always-allow`),
  interceptExecution: (id: number, conversationId?: number) =>
    get<import("@/lib/types").InterceptExecution>(
      `/intercept/history/${id}/execution${conversationId ? `?conversation=${conversationId}` : ""}`,
    ),
  interceptDetail: (id: number) => get<InterceptDetail>(`/intercept/history/${id}`),
  interceptHistory: () => get<{ items: InterceptApprovalRow[] }>("/intercept/history").then((r) => arr(r.items)),
  interceptHistoryPage: (page = 1, size = 20, filter: InterceptApprovalFilter = {}) =>
    get<{ items: InterceptApprovalRow[]; total?: number }>(
      `/intercept/history?${interceptPageQuery(page, size, filter)}`,
    ).then((r) => ({
      items: arr(r.items),
      total: r.total ?? r.items?.length ?? 0,
    })),
  interceptTaskPendingSummary: (taskId: string, signal?: AbortSignal) =>
    MOCK
      ? Promise.resolve<import("@/lib/types").InterceptPendingSummary>({ total: 0, agents: [] })
      : http<import("@/lib/types").InterceptPendingSummary>(
          `/intercept/task/${encodeURIComponent(taskId)}/pending-summary`,
          { signal },
        ),
  interceptTask: (taskId: string) =>
    get<{ items: InterceptApprovalRow[] }>(`/intercept/task/${taskId}`).then((r) => arr(r.items)),
  interceptTaskPage: (taskId: string, page = 1, size = 20, filter: InterceptApprovalFilter = {}) =>
    get<{ items: InterceptApprovalRow[]; total?: number }>(
      `/intercept/task/${encodeURIComponent(taskId)}?${interceptPageQuery(page, size, filter)}`,
    ).then((r) => ({
      items: arr(r.items),
      total: r.total ?? r.items?.length ?? 0,
    })),

  // ---- intercept tool-config (global tool interception scope) ----
  interceptGetToolConfig: async (): Promise<{ enabled_tools: string[] }> => {
    if (MOCK) return { enabled_tools: ["bash"] };
    const r = await apiFetch("/intercept/tool-config");
    if (!r.ok) throw new Error(await r.text());
    return r.json();
  },
  interceptSetToolConfig: async (enabledTools: string[]): Promise<void> => {
    if (MOCK) return;
    const r = await apiFetch("/intercept/tool-config", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ enabled_tools: enabledTools }),
    });
    if (!r.ok) throw new Error(await r.text());
  },

  // ---- intercept LLM judge (model fallback approval, global config) ----
  interceptGetJudgeConfig: () => get<JudgeConfig>("/intercept/judge"),
  interceptSetJudgeConfig: (cfg: JudgeConfig) => put<{ ok: boolean }>("/intercept/judge", cfg),
  interceptJudgeUsage: (days = 30) => get<JudgeUsage>(`/intercept/judge/usage?days=${days}`),

  // ---- commands (tool execution history, any tool) ----
  commands: (params?: { task?: string; q?: string; page?: number; size?: number }) => {
    const sp = new URLSearchParams();
    if (params?.task) sp.set("task", params.task);
    if (params?.q) sp.set("q", params.q);
    sp.set("page", String(params?.page ?? 0));
    sp.set("size", String(params?.size ?? 50));
    return get<{ commands: CommandRecord[]; total: number }>(`/commands?${sp}`);
  },
  // Per-tool call counts; reuses the list's task/q filters and stats the whole result set, not the current page.
  commandStats: (params?: { task?: string; q?: string }) => {
    const sp = new URLSearchParams();
    if (params?.task) sp.set("task", params.task);
    if (params?.q) sp.set("q", params.q);
    return get<{ stats: ToolStat[] }>(`/commands/stats?${sp}`);
  },

  // ---- LLM records ----
  llmRecords: (params?: { model?: string; session?: string; task?: string; page?: number; size?: number }) => {
    const sp = new URLSearchParams();
    if (params?.model) sp.set("model", params.model);
    if (params?.session) sp.set("session", params.session);
    if (params?.task) sp.set("task", params.task);
    if (params?.page !== undefined) sp.set("page", String(params.page));
    sp.set("size", String(params?.size ?? 50));
    return get<{ records: LLMRecordItem[]; total: number }>(`/llm/records?${sp}`);
  },
  llmRecordDetail: (id: number) => get<LLMRecordDetail>(`/llm/records/${id}`),
  llmTasks: () => get<{ tasks: LLMTask[] }>(`/llm/records/tasks`),
  llmRecordsDeleteTask: (task: string) => del<{ deleted: number }>(`/llm/records?task=${encodeURIComponent(task)}`),
  // Token usage of this task aggregated per model (from the always-on llm_usage metering
  // ledger, exact per call, covering per-agent bindings / pooling / interrupted spend).
  tokensByModel: (task: string) =>
    get<{ models: ModelTokenStat[] }>(`/llm/records/by-model?task=${encodeURIComponent(task)}`),

  // ---- 0.7.0 fork-only endpoints (merged from main) ----
  knowledgeSearch: (query: string) =>
    get<{
      hits: { id: number; title: string; snippet?: string; category?: string; verified: boolean }[] | null;
      degraded: boolean;
    }>(`/knowledge?q=${encodeURIComponent(query)}`),
  knowledgeDocuments: (
    task: string | undefined,
    includeGlobal: boolean,
    q = "",
    category = "",
    offset = 0,
  ): Promise<KnowledgeDocumentPage> =>
    MOCK
      ? Promise.resolve({ items: [], has_more: false })
      : get<KnowledgeDocumentPage>(
          `/knowledge/documents?${new URLSearchParams({ ...(task ? { task } : {}), include_global: String(includeGlobal), q, category, offset: String(offset) })}`,
        ),
  knowledgeEmbedding: (): Promise<KnowledgeEmbeddingConfig> =>
    MOCK
      ? Promise.resolve({ enabled: false, base_url: "", model: "" })
      : get<KnowledgeEmbeddingConfig>("/knowledge/embedding"),
  saveKnowledgeEmbedding: (config: KnowledgeEmbeddingConfig) =>
    put<KnowledgeEmbeddingConfig>("/knowledge/embedding", config),
  testKnowledgeEmbedding: (config: KnowledgeEmbeddingConfig) =>
    post<{ ok: boolean; dimension?: number; error?: string }>("/knowledge/embedding/test", config),
  knowledgeIndex: (id: string, task?: string) =>
    get<KnowledgeIndexStatus>(
      `/knowledge/documents/${encodeURIComponent(id)}/index?${new URLSearchParams(task ? { task } : {})}`,
    ),
  buildKnowledgeIndex: (id: string, task?: string, incremental = false) =>
    post<KnowledgeIndexStatus>(
      `/knowledge/documents/${encodeURIComponent(id)}/index?${new URLSearchParams({ ...(task ? { task } : {}), incremental: String(incremental) })}`,
      {},
    ),
  pendingKnowledgeIndexes: (task?: string, after = "") =>
    get<KnowledgeIndexCandidatePage>(
      `/knowledge/documents/index-pending?${new URLSearchParams({ ...(task ? { task } : {}), after })}`,
    ),
  knowledgeRetrievals: (task?: string): Promise<KnowledgeRetrieval[]> =>
    MOCK
      ? Promise.resolve([])
      : get<KnowledgeRetrieval[]>(`/knowledge/retrievals?${new URLSearchParams(task ? { task } : {})}`),
  knowledgeDocument: (id: string, task?: string, includeGlobal = false) =>
    get<KnowledgeDocument>(
      `/knowledge/documents/${encodeURIComponent(id)}?${new URLSearchParams({ ...(task ? { task } : {}), include_global: String(includeGlobal) })}`,
    ),
  saveKnowledgeDocument: (
    doc: Pick<KnowledgeDocument, "title" | "category" | "content">,
    task?: string,
    id?: string,
  ) =>
    id
      ? put<KnowledgeDocument>(
          `/knowledge/documents/${encodeURIComponent(id)}?${new URLSearchParams(task ? { task } : {})}`,
          doc,
        )
      : post<KnowledgeDocument>(`/knowledge/documents?${new URLSearchParams(task ? { task } : {})}`, doc),
  deleteKnowledgeDocument: (id: string, task?: string) =>
    del<{ ok: boolean }>(`/knowledge/documents/${encodeURIComponent(id)}?${new URLSearchParams(task ? { task } : {})}`),
  uploadKnowledgeDocument: async (
    file: File,
    category: string,
    task?: string,
    ocr?: { forceOCR: boolean; ocrLanguage: string },
  ) => {
    const data = new FormData();
    data.append("file", file);
    data.append("category", category);
    if (ocr) {
      data.append("force_ocr", String(ocr.forceOCR));
      data.append("ocr_language", ocr.ocrLanguage);
    }
    const token = getToken();
    const r = await fetch(`/api/knowledge/documents/upload?${new URLSearchParams(task ? { task } : {})}`, {
      method: "POST",
      body: data,
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!r.ok) {
      const error = await r.json().catch(() => ({}));
      throw new Error(error.error || `Upload failed: ${r.status}`);
    }
    const document = (await r.json()) as KnowledgeDocument;
    return { ...document, reused: r.headers.get("X-ARTEX-Knowledge-Upload") === "reused" };
  },
  knowledgeEntry: (id: number) =>
    get<{
      id: number;
      title: string;
      category?: string;
      kind?: string;
      usage?: string;
      content: string;
      verified: boolean;
    }>(`/knowledge?id=${id}`),
  checkReleaseUpdate: () => get<import("./types").ReleaseUpdate>("/update/check"),
  privacyExposure: () =>
    get<{
      listen_address: string;
      scope: "loopback" | "all_interfaces" | "specific_interface" | "unknown";
      public_reachability: "not_tested";
      detail: string;
    }>("/privacy/exposure"),
  taskOutcome: (id: string) => get<TaskOutcome>(`/tasks/${encodeURIComponent(id)}/outcome`),
  taskLessonEvaluation: (id: string) => get<LessonEvaluation>(`/tasks/${encodeURIComponent(id)}/lessons/evaluation`),
  remediationList: (filters: { stage?: string; severity?: string; q?: string; page?: number; limit?: number }) => {
    const q = new URLSearchParams();
    if (filters.stage) q.set("stage", filters.stage);
    if (filters.severity) q.set("severity", filters.severity);
    if (filters.q) q.set("q", filters.q);
    q.set("page", String(filters.page ?? 1));
    q.set("limit", String(filters.limit ?? 25));
    return get<import("./types").RemediationList>(`/remediation?${q}`);
  },
  remediationDetail: (id: string, before?: number) =>
    get<import("./types").RemediationDetail>(
      `/exploration/findings/${encodeURIComponent(id)}/remediation${before === undefined ? "" : `?before=${before}`}`,
    ),
  addRemediationEvent: (id: string, input: import("./types").RemediationMutation) =>
    post<import("./types").RemediationDetail>(
      `/exploration/findings/${encodeURIComponent(id)}/remediation/events`,
      input,
    ),
  taskReportLibrary: (q = "", format = "", offset = 0) =>
    get<import("./types").TaskReportLibraryItem[]>(
      `/report/library?${new URLSearchParams({ q, format, offset: String(offset) })}`,
    ),
  taskReportSnapshots: (task: string, offset = 0) =>
    get<import("./types").TaskReportSnapshot[]>(
      `/report/snapshots?${new URLSearchParams({ task, offset: String(offset) })}`,
    ),
  saveTaskReportSnapshot: (
    task: string,
    format: "md" | "docx",
    scope: "all" | "confirmed",
    locale: string,
    layout: "simple" | "professional",
    template: string,
    name: string,
  ) =>
    post<import("./types").TaskReportSnapshot>(
      `/report/snapshots?${new URLSearchParams({ task, format, scope, lang: locale, layout, template, name })}`,
      {},
    ),
  deleteTaskReportSnapshot: (task: string, id: string) =>
    del<{ ok: boolean }>(`/report/snapshots/${encodeURIComponent(id)}?${new URLSearchParams({ task })}`),
  downloadTaskReportSnapshot: async (task: string, id: string, format: "md" | "docx") => {
    const token = getToken();
    const r = await fetch(`/api/report/snapshots/${encodeURIComponent(id)}?${new URLSearchParams({ task })}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!r.ok) throw new Error(`Saved report: ${r.status}`);
    const blob = await r.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = downloadFilename(r.headers.get("Content-Disposition") ?? "", `task-report.${format}`);
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  },
  setReportTemplateLogo: (id: string, file?: File) =>
    http<import("./types").ReportTemplate>(
      `/report/templates/${encodeURIComponent(id)}/logo`,
      file
        ? { method: "PUT", body: file, headers: { "Content-Type": "application/octet-stream" } }
        : { method: "DELETE" },
    ),
  reportTemplates: () => get<import("./types").ReportTemplate[]>("/report/templates"),
  saveReportTemplate: (data: import("./types").ReportTemplateInput, id?: string) =>
    id
      ? put<import("./types").ReportTemplate>(`/report/templates/${encodeURIComponent(id)}`, data)
      : post<import("./types").ReportTemplate>("/report/templates", data),
  deleteReportTemplate: (id: string) => del<{ ok: boolean }>(`/report/templates/${encodeURIComponent(id)}`),
  findingReproduction: (id: string, contextTask?: string): Promise<FindingReproductionStep[]> =>
    MOCK
      ? Promise.resolve([])
      : get<FindingReproductionStep[]>(
          `/exploration/findings/${encodeURIComponent(id)}/reproduction${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
        ),
  saveFindingReproduction: (id: string, steps: FindingReproductionStep[], contextTask?: string) =>
    put<FindingReproductionStep[]>(
      `/exploration/findings/${encodeURIComponent(id)}/reproduction${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      { steps },
    ),
  orderFindingScreenshots: (id: string, ids: string[], contextTask?: string) =>
    put<FindingScreenshot[]>(
      `/exploration/findings/${encodeURIComponent(id)}/screenshots/order${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      { ids },
    ),
  findingScreenshots: (id: string, contextTask?: string): Promise<FindingScreenshot[]> =>
    MOCK
      ? Promise.resolve([])
      : get<FindingScreenshot[]>(
          `/exploration/findings/${encodeURIComponent(id)}/screenshots${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
        ),
  uploadFindingScreenshot: async (id: string, file: File, caption: string, bindingId: string, contextTask?: string) => {
    const form = new FormData();
    form.append("image", file);
    form.append("caption", caption);
    if (bindingId) form.append("binding_id", bindingId);
    const token = getToken();
    const r = await fetch(
      `/api/exploration/findings/${encodeURIComponent(id)}/screenshots${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      {
        method: "POST",
        body: form,
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      },
    );
    if (!r.ok) {
      const error = await r.json().catch(() => ({}));
      throw new Error(error.error || `Upload failed: ${r.status}`);
    }
    return r.json() as Promise<FindingScreenshot>;
  },
  readFindingScreenshot: async (id: string, screenshotId: string, contextTask?: string) => {
    const token = getToken();
    const r = await fetch(
      `/api/exploration/findings/${encodeURIComponent(id)}/screenshots/${encodeURIComponent(screenshotId)}${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      },
    );
    if (!r.ok) throw new Error(`Image request failed: ${r.status}`);
    if (!["image/png", "image/jpeg"].includes(r.headers.get("Content-Type") ?? ""))
      throw new Error("Unexpected screenshot format");
    return r.blob();
  },
  editFindingScreenshot: (id: string, screenshotId: string, caption: string, contextTask?: string) =>
    patch<{ ok: boolean }>(
      `/exploration/findings/${encodeURIComponent(id)}/screenshots/${encodeURIComponent(screenshotId)}${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
      { caption },
    ),
  deleteFindingScreenshot: (id: string, screenshotId: string, contextTask?: string) =>
    del<{ ok: boolean }>(
      `/exploration/findings/${encodeURIComponent(id)}/screenshots/${encodeURIComponent(screenshotId)}${contextTask ? `?context_task=${encodeURIComponent(contextTask)}` : ""}`,
    ),
  trafficGroups: (page = 0, size = 20) => get<TrafficGroupsResp>(`/traffic/groups?page=${page}&size=${size}`),
  reportDOCX: async (
    task: string,
    locale: "zh-CN" | "zh-TW" | "en" = "zh-CN",
    scope: "all" | "confirmed" = "all",
    layout: "simple" | "professional" = "professional",
    template?: string,
  ) => {
    const token = getToken();
    const params = new URLSearchParams({ task, lang: locale, format: "docx", scope, layout });
    if (template) params.set("template", template);
    const r = await fetch(`/api/report?${params}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!r.ok) throw new Error(`report: ${r.status}`);
    if (!r.headers.get("Content-Type")?.includes("wordprocessingml.document"))
      throw new Error("Unexpected report format");
    const blob = await r.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = downloadFilename(r.headers.get("Content-Disposition") ?? "", "task-report.docx");
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  },
  externalTools: () => get<ExternalToolInventory>("/tools/packages"),
  exportOfflineTools: async (): Promise<Blob> => {
    if (MOCK) throw new Error("演示模式无法导出实际工具");
    const token = getToken();
    const response = await fetch("/api/tools/packages/offline/export", {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!response.ok) {
      const payload = (await response.json().catch(() => ({}))) as { error?: string };
      throw new Error(payload.error || `离线包导出失败：HTTP ${response.status}`);
    }
    return response.blob();
  },
  importOfflineTools: (file: File) =>
    http<{ ok: boolean; installed: string[] }>("/tools/packages/offline/import", {
      method: "POST",
      headers: { "Content-Type": "application/zip" },
      body: file,
    }),
  externalToolRelease: (id: string) => get<ExternalToolRelease>(`/tools/packages/${encodeURIComponent(id)}/release`),
  installExternalTool: (id: string, version: string, sha256: string) =>
    post<{ ok: boolean; version: string; sha256: string; path: string }>(
      `/tools/packages/${encodeURIComponent(id)}/install`,
      { version, sha256 },
    ),
  rollbackExternalTool: (id: string) =>
    post<{ ok: boolean; version: string }>(`/tools/packages/${encodeURIComponent(id)}/rollback`, {}),
  uninstallExternalTool: (id: string) => del<{ ok: boolean }>(`/tools/packages/${encodeURIComponent(id)}/managed`),
  // ---- 0.7.0 内网能力整合：二开带来的接口 ----
  systemResources: () => get<SystemResources>("/system/resources"),
  // 侧栏徽章：任务数/C2 会话/代理池健康，一次请求拿全
  sidebarStatus: () => get<SidebarStatus>("/sidebar-status"),
  // MCP 预设：后端算好绝对路径，前端一键填表
  mcpPresets: () => get<McpPresetsResp>("/mcp/presets"),
  // 清空日志：同时删 server_logs 和内存环，否则切页面又会从另一处捞出来。
  clearLogs: () => del<{ deleted: number }>("/logs"),
  // 后端应用版本号（release 时由 ldflags 注入，默认 "dev"）。
  testEgressProxy: (patch: { global_proxy?: string; probe_url?: string }) =>
    post<EgressReport>(`/settings/proxy/test`, patch),
  // ---- IP 代理池 ----
  // 贴机场订阅（Shadowrocket/Clash base64）→ 解析节点 → 内置 mihomo 转本地
  // SOCKS5 → 写 global_proxy 生效。agent 遇到封禁可自动切下一个节点。
  // probe=true 强制重新探测出口 IP（默认走 30 秒缓存）
  proxyPoolState: (probe = false) => get<ProxyPoolState>(`/ip-proxy-pool/state${probe ? "?probe=1" : ""}`),
  proxyPoolFetch: (url: string) =>
    post<{ ok: boolean; count: number; nodes: ProxyPoolNode[] }>("/ip-proxy-pool/fetch", { url }),
  proxyPoolEnable: () => post<{ ok: boolean; global_proxy: string; current_node: string }>("/ip-proxy-pool/enable", {}),
  proxyPoolDisable: () => post<{ ok: boolean; restored_proxy: string }>("/ip-proxy-pool/disable", {}),
  proxyPoolSwitch: (name: string) => post<{ ok: boolean; current_node: string }>("/ip-proxy-pool/switch", { name }),
  proxyPoolTest: () =>
    post<{
      ok: boolean;
      alive: number;
      total: number;
      nodes: ProxyPoolNode[];
      current_node: string;
      // proxy = 真实代理延迟（已启用）；tcp = 仅连通性（未启用）
      mode: "proxy" | "tcp";
    }>("/ip-proxy-pool/test", {}),
  // 开关「命中封禁自动换节点」。此前没有这个 API，AutoSwitch 恒为 false。
  proxyPoolSetAutoSwitch: (enabled: boolean) =>
    post<{ ok: boolean; auto_switch: boolean }>("/ip-proxy-pool/autoswitch", { enabled }),
  proxyPoolRotate: () => post<{ ok: boolean; switched_to: string }>("/ip-proxy-pool/rotate", {}),
  // ---- 网关型代理池（CLIProxy / IPIDEA 这类）----
  // 保存网关配置并生成 N 个 sid 节点（只生成不启用，对应订阅型的「拉取」）
  proxyPoolSetGateway: (gw: ProxyPoolGateway) =>
    post<{ ok: boolean; count: number; nodes: ProxyPoolNode[]; gateway: ProxyPoolGateway }>("/ip-proxy-pool/gateway", gw),
  // ---- 静态代理池（长效静态 ISP：固定 IP:端口 + 账密）----
  proxyPoolSetStatic: (body: { lines: string; scheme: string; upstream: string }) =>
    post<{ ok: boolean; count: number; nodes: ProxyPoolNode[]; errors: string[] }>("/ip-proxy-pool/static", body),
  // 换一批 IP：重新生成所有 sid，丢弃旧 IP
  proxyPoolRefreshGateway: () =>
    post<{ ok: boolean; count: number; nodes: ProxyPoolNode[] }>("/ip-proxy-pool/gateway/refresh", {}),
  // 只换当前节点的 sid（换它的出口 IP，不换节点）
  proxyPoolRotateSID: () => post<{ ok: boolean; node: string }>("/ip-proxy-pool/gateway/rotate-sid", {}),
  // ---- auth ----
  // guest_enabled/guest_username:后端 0.3.64 起返回,登录页据此显示游客入口。
  me: () => get<{ role: string; guest: boolean }>("/me"),
  // 管理员设置/关闭游客只读入口。密码传空串 = 关闭。
  // 注意路径:不是 /auth/guest。后端 /api/auth/* 整段免鉴权,游客配置接口
  // 必须在 /api/guest/access 下才受保护。
  setGuestPassword: (password: string) => post<{ enabled: boolean }>("/guest/access", { password }),
  // gate_path:服务端给的门控入口(/g-xxx)。分享链接必须带它,否则对方只看到假 nginx 页。
  guestStatus: () => get<{ enabled: boolean; username: string; gate_path?: string }>("/guest/access"),
  updateTaskMetadata: (
    id: string,
    input: { name?: string; pinned?: boolean; remark?: string; worker_count?: number },
  ) => patch<Task>(`/tasks/${id}`, input),
  taskExperts: (id: string) =>
    get<{ experts: TaskExpertRun[] | null }>(`/tasks/${id}/experts`).then((r) => arr(r.experts)),
  // 重跑一条没跑成功的意图(blocked/exhausted/stopped)：置回 open，worker 会重新认领、从头再跑。
  armorStatus: () => get<ArmorStatus>("/armor/status"),
  // 最近落库的拒答样本（第三层闭环）
  armorRefusalSamples: (limit = 50) =>
    get<{ samples: ArmorRefusalSample[]; today: number }>(`/armor/refusal-samples?limit=${limit}`),
  // AI 改写：用模型把一段文本改写成中性表述（返回 原文/词表/AI 三份对照）
  armorAIRewrite: (text: string) => post<ArmorAIRewriteResult>("/armor/ai-rewrite", { text }),
  // AI 从拒答样本里提炼规则；apply=true 直接写库并生效
  armorAIProposeRules: (opts: { texts?: string[]; limit?: number; apply?: boolean }) =>
    post<ArmorProposeResult>("/armor/ai-propose-rules", opts),
  // 兜底模型（本地无反审查）：主模型三层尽败后接管执行
  armorFallback: () => get<{ profile_id: number }>("/armor/fallback"),
  setArmorFallback: (profileId: number) => post<{ ok: boolean }>("/armor/fallback", { profile_id: profileId }),
  // 扩展规则管理
  armorRules: () => get<ArmorRulesPayload>("/armor/rules"),
  saveArmorRule: (from: string, to: string, note = "") => post<{ ok: boolean }>("/armor/rules", { from, to, note }),
  toggleArmorRule: (id: number, enabled: boolean) => post<{ ok: boolean }>("/armor/rules/toggle", { id, enabled }),
  deleteArmorRule: (id: number) => del<{ ok: boolean }>(`/armor/rules?id=${id}`),
  // 规则改写预览：粘贴一段文本看会被改成什么
  armorNormalize: (text: string) => post<{ input: string; output: string }>("/armor/normalize", { text }),
  armorPresets: () => get<{ items: ArmorPreset[] }>("/armor/presets").then((r) => arr(r.items)),
  armorPreset: (id: number) => get<ArmorPreset>(`/armor/presets/${id}`),
  updateArmorPreset: (id: number, name: string, text: string) =>
    put<ArmorPreset>(`/armor/presets/${id}`, { name, text }),
  saveArmorPreset: (name: string, text: string) => post<ArmorPreset>("/armor/presets", { name, text }),
  deleteArmorPreset: (id: number) => del<{ ok: boolean }>(`/armor/presets/${id}`),
  applyArmorPreset: (id: number) =>
    post<{ ok: boolean; armor_prompt: string; armor_preset_active: string; name: string }>(
      `/armor/presets/${id}/apply`,
    ),
  taskChatRewind: (taskId: string, seg?: number) =>
    post<{ message: string; attachments?: ChatAttachment[]; deleted: number; seq_from: number; seg: number }>(
      `/tasks/${taskId}/chat/rewind${seg !== undefined ? `?seg=${seg}` : ""}`,
      {},
    ),
  vpsList: () => get<{ vps: VPSHost[]; callback_host: string }>(`/vps`),
  vpsCreate: (body: VPSPatch) => post<{ vps: VPSHost }>(`/vps`, body),
  vpsUpdate: (id: string, body: VPSPatch) => patch<{ vps: VPSHost }>(`/vps/${id}`, body),
  vpsDelete: (id: string) => del<{ deleted: string }>(`/vps/${id}`),
  vpsCheck: (id: string) => post<{ ok: boolean; message: string }>(`/vps/${id}/check`, {}),
  rewindConversation: (id: number) =>
    post<{ message: string; attachments?: ChatAttachment[]; deleted: number; seq_from: number }>(
      `/conversations/${id}/rewind`,
      {},
    ),
  nucleiTemplates: () =>
    get<{
      ready: "ok" | "unconfigured" | "missing";
      total: number;
      bytes: number;
      dir: string;
      config_path: string;
      config_ok: boolean;
      updated_at: string;
      groups: { name: string; count: number }[];
      scanned_at: string;
    }>("/tools/nuclei-templates"),
  skillList: () =>
    get<{ skills?: SkillItem[]; categories?: SkillCategoryOption[] }>("/skills").then((r) => ({
      skills: arr(r.skills),
      categories: arr(r.categories),
    })),
  setSkillCategory: (name: string, category: string) =>
    put<{ ok: boolean; category: string; source: string }>(`/skills/${name}/category`, { category }),
  /** 技能正文/脚本全文检索（只读 PG 索引，不触发磁盘扫描）。 */
  searchSkillDocs: (q: string, limit = 40) =>
    get<{ hits?: SkillSearchHit[]; q: string }>(`/skills/search?q=${encodeURIComponent(q)}&limit=${limit}`).then((r) =>
      arr(r.hits),
    ),
  /** 手动重建全文索引（技能增删改后会自动刷新，这是兜底入口）。 */
  reindexSkillDocs: () => post<{ ok: boolean; docs: number; skills: number; took_ms: number }>("/skills/reindex"),
  // ---- 知识库（只读浏览；浏览不记复用，hit_count 只属于 agent 的 kb_get）----
  kbStatus: () => get<KbStatus>("/kb/status"),
  // 知识库外部交换：导出为可移植 JSON / 从别人的 JSON 合并进来。
  // 导出用 fetch 直接拿 blob（要触发浏览器下载），导入走 multipart 之外的裸 body。
  kbExportURL: (opts: { content?: boolean; tags?: string; verifiedOnly?: boolean } = {}) => {
    const q = new URLSearchParams();
    if (opts.content === false) q.set("content", "0");
    if (opts.tags) q.set("tags", opts.tags);
    if (opts.verifiedOnly) q.set("verified", "1");
    q.set("download", "1");
    return `/api/kb/export?${q.toString()}`;
  },
  kbImport: (payload: unknown, opts: { dryRun?: boolean; overwrite?: boolean } = {}) => {
    const q = new URLSearchParams();
    if (opts.dryRun !== false) q.set("dry_run", "1");
    else q.set("dry_run", "0");
    if (opts.overwrite) q.set("overwrite", "1");
    return post<KbImportResult>(`/kb/import?${q.toString()}`, payload);
  },
  kbSearch: (p: KbSearchParams = {}) => {
    const qs = new URLSearchParams();
    if (p.q) qs.set("q", p.q);
    if (p.category) qs.set("category", p.category);
    if (p.kind) qs.set("kind", p.kind);
    if (p.verified) qs.set("verified", "1");
    if (p.tag) qs.set("tag", p.tag);
    if (p.component) qs.set("component", p.component);
    if (p.cve) qs.set("cve", p.cve);
    if (p.polarity) qs.set("polarity", p.polarity);
    if (p.content === false) qs.set("content", "0");
    qs.set("limit", String(p.limit ?? 100));
    return get<KbSearchResult>(`/kb/search?${qs.toString()}`);
  },
  kbEntry: (code: string) => get<KbEntry>(`/kb/entry?code=${encodeURIComponent(code)}`),
  // ---- 任务收尾的入库候选（不自动写库，人工确认）----
  kbTaskCandidates: (taskId: string) =>
    get<{
      items: Array<{
        id: number;
        title: string;
        vuln_class: string;
        severity: string;
        status: string;
        summary: string;
        suggested_category: string;
        has_report: boolean;
        report_excerpt?: string;
      }>;
      total: number;
    }>(`/tasks/${encodeURIComponent(taskId)}/kb-candidates`),
  // ---- 人工新增知识条目（KB 页表单）----
  kbCreateEntry: (input: {
    title: string;
    code?: string;
    kind?: string;
    category: string;
    cve?: string;
    component?: string;
    versions?: string;
    severity?: string;
    language?: string;
    source?: string;
    source_url?: string;
    description?: string;
    usage?: string;
    content?: string;
    filename?: string;
    verified?: boolean;
    verified_note?: string;
    engagement_id?: string;
    engagement_name?: string;
    asset_target?: string;
    found_by_agent?: string;
    tags?: string;
    polarity?: string;
  }) => post<{ id: number; code: string; created: boolean; path: string }>("/kb/entry", input),
  interceptClearHistory: (before?: string) =>
    del<{ deleted: number }>(`/intercept/history${before ? `?before=${encodeURIComponent(before)}` : ""}`),
  checkUpdate: (force = false) => get<UpdateCheck>(`/update/check${force ? "?force=1" : ""}`),
  // 202 即返回，实际下载在后台跑，进度走 /api/update/stream。
  applyUpdate: () => post<{ ok: boolean; target: string }>(`/update/apply`),
  rollbackUpdate: () => post<{ ok: boolean }>(`/update/rollback`),
  intranetTopology: (taskId?: string) =>
    get<IntranetTopology>(`/intranet/topology${taskQuery(taskId)}`).then(
      (r): IntranetTopology => ({
        nodes: arr(r.nodes),
        edges: arr(r.edges),
        segments: arr(r.segments),
      }),
    ),
  shellSessions: (taskId?: string) =>
    get<{ items: ShellSession[] }>(`/sessions${taskQuery(taskId)}`).then((r) => arr(r.items)),
  // timeout 单位为秒，省略则由后端用默认值。
  sessionExec: (id: string, command: string, timeout?: number) =>
    post<SessionExecResult>(`/sessions/${encodeURIComponent(id)}/exec`, {
      command,
      ...(timeout ? { timeout } : {}),
    }),
  sessionList: (id: string, path: string) =>
    post<{ entries: SessionFsEntry[] }>(`/sessions/${encodeURIComponent(id)}/list`, { path }).then((r) =>
      arr(r.entries),
    ),
  sessionRead: (id: string, path: string) =>
    post<SessionReadResult>(`/sessions/${encodeURIComponent(id)}/read`, { path }),
  sessionWrite: (id: string, path: string, contentBase64: string) =>
    post<{ ok: boolean; bytes: number }>(`/sessions/${encodeURIComponent(id)}/write`, {
      path,
      content_base64: contentBase64,
    }),
  // PHP 马直接 eval PHP 代码（不经过 shell；safe_mode 目标的替代通道）。
  sessionEval: (id: string, code: string, timeout?: number) =>
    post<{ stdout: string; ms: number }>(`/sessions/${encodeURIComponent(id)}/eval`, {
      code,
      ...(timeout ? { timeout } : {}),
    }),
  // op: delete | rename | mkdir（delete 目录要求为空；rename 需要 to）。
  sessionFileOp: (id: string, op: "delete" | "rename" | "mkdir", path: string, to?: string) =>
    post<{ ok: boolean }>(`/sessions/${encodeURIComponent(id)}/fileop`, {
      op,
      path,
      ...(to ? { to } : {}),
    }),
  // 原样下载目标侧文件（绕开 /read 的 64KB 展示截断，服务端 32MB 上限）。
  sessionDownload: async (id: string, path: string): Promise<Blob> => {
    const token = getToken();
    const r = await fetch(`/api/sessions/${encodeURIComponent(id)}/download?path=${encodeURIComponent(path)}`, {
      headers: { ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    });
    if (!r.ok) {
      let msg = `下载失败: ${r.status}`;
      try {
        const payload = (await r.json()) as { error?: string };
        if (payload?.error) msg = payload.error;
      } catch {
        /* 非 JSON 错误体，保留状态码文案 */
      }
      throw new Error(msg);
    }
    return r.blob();
  },
  // 人工探活:成功 alive=true;失败 alive=false 且 error 带原因(后端已诚实标 dead)。
  probeSession: (id: string) =>
    post<{ alive: boolean; ms?: number; error?: string }>(`/sessions/${encodeURIComponent(id)}/probe`),
  // 移交内网:以该会话的立足点主机为初始 scope 创建新内网任务,返回新任务 id(字符串)。
  // 400 = 无法确定立足点 IP;404 = 会话不存在。
  handoffSession: (id: string) => post<{ task_id: string }>(`/sessions/${encodeURIComponent(id)}/handoff`),
  deleteSession: (id: string) => del<{ ok: boolean }>(`/sessions/${encodeURIComponent(id)}`),
  // ---- webshell（WebShell 管理页）----
  // 执行/文件/探活沿用上面的 sessionExec/sessionList/sessionRead/sessionWrite/probeSession。
  webshells: () => get<{ items: WebShellRow[] }>("/webshell").then((r) => arr(r.items)),
  createWebshell: (input: {
    name?: string;
    url: string;
    password?: string;
    lang?: string;
    method?: string;
    cmd_param?: string;
    encoding?: string;
    target_os?: string;
    remark?: string;
    task_id?: number;
  }) => post<WebShellCreateResult>("/webshell", input),
  updateWebshell: (id: string, input: Record<string, unknown>) =>
    patch<{ id: number; reprobed?: boolean; kind?: string; platform?: string }>(
      `/webshell/${encodeURIComponent(id)}`,
      input,
    ),
  deleteWebshell: (id: string) => del<{ ok: boolean; id: number }>(`/webshell/${encodeURIComponent(id)}`),
  testWebshell: (id: string) => post<{ alive: boolean; error?: string }>(`/webshell/${encodeURIComponent(id)}/test`),
  webshellChat: (id: string, agentKey?: string) =>
    post<WebShellChatResult>(`/webshell/${encodeURIComponent(id)}/chat`, agentKey ? { agent_key: agentKey } : {}),
  webshellHistory: (id: string, limit = 100) =>
    get<{ items: WebshellCommand[] }>(`/webshell/${encodeURIComponent(id)}/history?limit=${limit}`).then((r) =>
      arr(r.items),
    ),
  clearWebshellHistory: (id: string) => del<{ ok: boolean }>(`/webshell/${encodeURIComponent(id)}/history`),
  registerWebshellAsset: (id: string) =>
    post<{ asset_id: number; existing: boolean }>(`/webshell/${encodeURIComponent(id)}/register-asset`),
  // ---- 内置 C2（/c2 页）----
  c2Listeners: () => get<{ items: C2Listener[] }>("/c2/listeners").then((r) => arr(r.items)),
  createC2Listener: (input: {
    name: string;
    kind: string;
    bind_host?: string;
    bind_port: number;
    path?: string;
    envelope?: string;
    remark?: string;
    start?: boolean;
  }) => post<{ id: number; started?: boolean; error?: string }>("/c2/listeners", input),
  startC2Listener: (id: string) => post<{ ok: boolean }>(`/c2/listeners/${encodeURIComponent(id)}/start`),
  stopC2Listener: (id: string) => post<{ ok: boolean }>(`/c2/listeners/${encodeURIComponent(id)}/stop`),
  deleteC2Listener: (id: string) => del<{ ok: boolean }>(`/c2/listeners/${encodeURIComponent(id)}`),
  c2Payload: (id: string, os: "windows" | "linux") =>
    get<C2PayloadResult>(`/c2/listeners/${encodeURIComponent(id)}/payload?os=${os}`),
  c2Sessions: (listenerId?: string, status?: string) =>
    get<{ items: C2Session[] }>(
      `/c2/sessions?listener_id=${encodeURIComponent(listenerId ?? "")}&status=${encodeURIComponent(status ?? "")}`,
    ).then((r) => arr(r.items)),
  deleteC2Session: (id: string) => del<{ ok: boolean }>(`/c2/sessions/${encodeURIComponent(id)}`),
  c2CreateTask: (
    sessionId: string,
    input: { type?: string; command?: string; path?: string; data?: string; seconds?: number },
  ) =>
    post<{ id: number; status: string; error?: string }>(`/c2/sessions/${encodeURIComponent(sessionId)}/tasks`, input),
  c2Chat: (sessionId: string, agentKey?: string) =>
    post<C2ChatResult>(`/c2/sessions/${encodeURIComponent(sessionId)}/chat`, agentKey ? { agent_key: agentKey } : {}),
  c2Files: (sessionId: string) =>
    get<{ items: C2File[] }>(`/c2/sessions/${encodeURIComponent(sessionId)}/files`).then((r) => arr(r.items)),
  c2Tasks: (sessionId?: string, limit = 100) =>
    get<{ items: C2Task[] }>(`/c2/tasks?session_id=${encodeURIComponent(sessionId ?? "")}&limit=${limit}`).then((r) =>
      arr(r.items),
    ),
  c2CancelTask: (id: string) => post<{ ok: boolean }>(`/c2/tasks/${encodeURIComponent(id)}/cancel`),
  c2Events: (sessionId?: string, limit = 200) =>
    get<{ items: C2Event[] }>(`/c2/events?session_id=${encodeURIComponent(sessionId ?? "")}&limit=${limit}`).then((r) =>
      arr(r.items),
    ),
  tunnels: (taskId?: string) => get<{ items: TunnelInfo[] }>(`/tunnels${taskQuery(taskId)}`).then((r) => arr(r.items)),
  teardownTunnel: (id: string) => post<{ ok: boolean }>(`/tunnels/${encodeURIComponent(id)}/teardown`),
  credentials: (taskId?: string) =>
    get<{ items: Credential[] }>(`/credentials${taskQuery(taskId)}`).then((r) => arr(r.items)),
  getAutoAllow: () => get<AutoAllowState>("/guard/auto-allow"),
  setAutoAllow: (enabled: boolean, hours: number) => put<AutoAllowState>("/guard/auto-allow", { enabled, hours }),
  pendingScope: (taskId: string, all = false) =>
    get<{ items: PendingScopeRow[] }>(`/tasks/${encodeURIComponent(taskId)}/pending-scope${all ? "?all=1" : ""}`).then(
      (r) => arr(r.items),
    ),
  // approve 把网段写入任务 scope,guard 后续放行;dismiss 忽略。
  // 409 = 已被(并发)决定,调用方刷新列表即可。
  decidePendingScope: (id: number, action: "approve" | "dismiss") =>
    post<PendingScopeRow>(`/pending-scope/${id}/decide`, { action }),
  // ---- maintenance (junk cleanup) ----
  cleanupScan: () => get<CleanupReport>("/maintenance/cleanup"),
  cleanupRun: (keys: string[]) => post<CleanupResult>("/maintenance/cleanup", { keys }),
};

// ---- 0.7.0 fork-only api exports (merged from main) ----
export class ApiResponseError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "ApiResponseError";
  }
}

// ---- 0.7.0：随二开移植进来的辅助类型 ----
export function tokenRole(): string {
  const token = getToken();
  if (!token) return "admin";
  try {
    const parts = token.split(".");
    if (parts.length !== 3) return "admin";
    const payload = JSON.parse(atob(parts[1].replace(/-/g, "+").replace(/_/g, "/")));
    return payload.role === "guest" ? "guest" : "admin";
  } catch {
    return "admin";
  }
}

export function isGuest(): boolean {
  return tokenRole() === "guest";
}

export interface CleanupChild {
  key: string;
  name: string;
  bytes: number;
  kind: "dir" | "file";
}

export interface CleanupItem {
  key: string;
  label: string;
  hint: string;
  count: number;
  bytes: number;
  sample?: string[];
  children?: CleanupChild[];
}

export interface CleanupReport {
  items: CleanupItem[];
  total_count: number;
  total_bytes: number;
  data_dir: string;
}

export interface CleanupResult {
  deleted: number;
  freed_bytes: number;
  failed: string[];
}

export interface ProxyPoolNode {
  name: string;
  server: string;
  port: number;
  type: string;
  delay: number; // 毫秒；0=未知，-1=失败
  alive: boolean;
}

export interface ProxyPoolGateway {
  host: string;
  port: number;
  username: string;
  password: string;
  duration: number; // 粘性会话时长（分钟）
  node_count: number; // 生成多少个 sid 节点
  scheme: string; // http | socks5
  upstream: string; // 前置代理，如 http://127.0.0.1:7892（连网关前先经它出去）
  account: string; // 纯账号（不含 region/sid 参数）
  region: string; // 国家代码：Rand=全球随机 / US / JP / SG …
  session_type: string; // sticky（固定 N 条 IP）| rotating（每次请求换 IP）
}

export interface ProxyPoolState {
  subscription_url: string;
  nodes: ProxyPoolNode[];
  active_name: string;
  enabled: boolean;
  auto_switch: boolean;
  fail_count: number;
  last_fetch_at: string;
  last_error: string;
  mihomo_running: boolean;
  current_node: string;
  egress_url: string;
  log_tail: string[];
  global_proxy: string;
  // 经代理池出去时外界看到的 IP —— 与顶栏「出口 IP」显示的是同一个值
  exit_ip: string;
  exit_error: string;
  exit_checked_at: string;
  // 启用前的 global_proxy（停用时恢复它）
  prev_proxy: string;
  // 启动时被 mihomo 拒绝、已自动剔除的节点（正常降级，不是失败）
  skipped: string[];
  // 池类型：subscription（机场订阅）| gateway（网关账密）
  kind: string;
  gateway?: ProxyPoolGateway;
  static?: { lines: string; scheme: string; upstream: string };
}

export interface ResourceSample {
  at: number; // unix 秒
  cpu: number; // 0-100
  memory: number; // 0-100
  disk: number; // 0-100
}

export interface SystemResources {
  cpu: { percent: number; cores: number; per_core: number[] };
  memory: { total: number; used: number; percent: number };
  disk: { path: string; total: number; used: number; free: number; percent: number };
  host: { uptime: number; hostname: string; platform: string };
  process: { heap_mb: number; goroutines: number };
  history: ResourceSample[];
  at: number;
}

export interface SidebarStatus {
  tasks_running: number;
  tasks_paused: number;
  findings: number;
  c2_sessions: number;
  assets: number;
  pool_enabled: boolean;
  pool_healthy: boolean;
  pending_approvals: number;
}

export interface McpPreset {
  id: string;
  name: string;
  description: string;
  transport: string;
  command: string;
  args: string[];
  env: Record<string, string>;
  note: string;
}

export interface McpPresetsResp {
  presets: McpPreset[];
  python: string;
  python_found: boolean;
  mcp_dir: string;
}

import { downloadFilename } from "@/lib/download-filename";
import type {
  ArmorAIRewriteResult,
  ArmorPreset,
  ArmorProposeResult,
  ArmorRefusalSample,
  ArmorRulesPayload,
  ArmorStatus,
  AutoAllowState,
  C2ChatResult,
  C2Event,
  C2File,
  C2Listener,
  C2PayloadResult,
  C2Session,
  C2Task,
  Credential,
  EgressReport,
  ExternalToolInventory,
  ExternalToolRelease,
  FindingReproductionStep,
  FindingScreenshot,
  IntranetTopology,
  KbEntry,
  KbImportResult,
  KbSearchParams,
  KbSearchResult,
  KbStatus,
  KnowledgeDocument,
  KnowledgeDocumentPage,
  KnowledgeEmbeddingConfig,
  KnowledgeIndexCandidatePage,
  KnowledgeIndexStatus,
  KnowledgeRetrieval,
  LessonEvaluation,
  PendingScopeRow,
  SessionExecResult,
  SessionFsEntry,
  SessionReadResult,
  ShellSession,
  SkillCategoryOption,
  SkillSearchHit,
  TaskExpertRun,
  TaskOutcome,
  TrafficGroupsResp,
  TunnelInfo,
  UpdateCheck,
  VPSHost,
  VPSPatch,
  WebShellChatResult,
  WebShellCreateResult,
  WebShellRow,
  WebshellCommand,
} from "@/lib/types";
