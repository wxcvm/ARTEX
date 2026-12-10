"use client";

import * as React from "react";

import { PlusIcon, SearchIcon, UploadIcon } from "lucide-react";
import { toast } from "sonner";

import {
  KnowledgeBatchIndex,
  KnowledgeEmbeddingSettings,
  KnowledgeIndexControl,
} from "@/components/knowledge-embedding-settings";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { KnowledgeDocument, KnowledgeRetrieval } from "@/lib/types";
import { uiText } from "@/lib/ui-locale";
import { useUiLocale } from "@/lib/ui-locale.client";

type Draft = { id?: string; title: string; category: string; content: string };
const blank = (): Draft => ({ title: "", category: "", content: "" });

export function KnowledgeDocumentLibrary({ taskId }: { taskId?: string }) {
  const locale = useUiLocale();
  const tr = (zh: string, en: string) => uiText(locale, zh, en);
  const [items, setItems] = React.useState<KnowledgeDocument[]>([]);
  const [query, setQuery] = React.useState("");
  const [category, setCategory] = React.useState("");
  const [filters, setFilters] = React.useState({ q: "", category: "" });
  const [includeGlobal, setIncludeGlobal] = React.useState(false);
  const [offset, setOffset] = React.useState(0);
  const [more, setMore] = React.useState(false);
  const [loading, setLoading] = React.useState(true);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");
  const [_revision, setRevision] = React.useState(0);
  const [selected, setSelected] = React.useState<KnowledgeDocument | null>(null);
  const [draft, setDraft] = React.useState<Draft | null>(null);
  const [files, setFiles] = React.useState<File[]>([]);
  const [uploadProgress, setUploadProgress] = React.useState("");
  const [uploadErrors, setUploadErrors] = React.useState<string[]>([]);
  const stopUpload = React.useRef(false);
  React.useEffect(
    () => () => {
      stopUpload.current = true;
    },
    [],
  );
  const [uploadCategory, setUploadCategory] = React.useState("");
  const [forceOCR, setForceOCR] = React.useState(false);
  const [ocrLanguage, setOCRLanguage] = React.useState("eng");
  const [deleting, setDeleting] = React.useState(false);
  const [history, setHistory] = React.useState<KnowledgeRetrieval[] | null>(null);
  const [historyBusy, setHistoryBusy] = React.useState(false);
  const [historyError, setHistoryError] = React.useState("");
  const [embeddingRevision, setEmbeddingRevision] = React.useState(0);
  const input = React.useRef<HTMLInputElement>(null);
  const request = React.useRef(0);

  React.useEffect(() => {
    let active = true;
    setLoading(true);
    setError("");
    api
      .knowledgeDocuments(taskId, includeGlobal, filters.q, filters.category, offset)
      .then((page) => {
        if (active) {
          setItems(page.items);
          setMore(page.has_more);
        }
      })
      .catch((e) => {
        if (active) {
          setItems([]);
          setMore(false);
          setError((e as Error).message);
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [taskId, includeGlobal, filters, offset]);

  async function loadHistory() {
    setHistoryBusy(true);
    setHistoryError("");
    try {
      setHistory(await api.knowledgeRetrievals(taskId));
    } catch (e) {
      setHistoryError((e as Error).message);
    } finally {
      setHistoryBusy(false);
    }
  }
  function refresh() {
    setOffset(0);
    setRevision((n) => n + 1);
  }
  function clearSelection() {
    request.current++;
    setSelected(null);
    setDraft(null);
    setDeleting(false);
  }
  async function open(doc: KnowledgeDocument) {
    const ticket = ++request.current;
    setBusy(true);
    setError("");
    setDraft(null);
    setSelected(null);
    setDeleting(false);
    try {
      const data = await api.knowledgeDocument(doc.id, taskId, includeGlobal);
      if (ticket === request.current) setSelected(data);
    } catch (e) {
      if (ticket === request.current) setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  const canEdit = selected && (selected.task_id || undefined) === taskId;
  async function save() {
    if (!draft || busy) return;
    setBusy(true);
    setError("");
    try {
      const saved = await api.saveKnowledgeDocument(
        { title: draft.title, category: draft.category, content: draft.content },
        taskId,
        draft.id,
      );
      setSelected(saved);
      setDraft(null);
      refresh();
      toast.success(tr("文档已保存", "Document saved"));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function upload() {
    if (!files.length || busy) return;
    setBusy(true);
    setError("");
    setUploadErrors([]);
    stopUpload.current = false;
    let count = 0,
      reused = 0;
    const failed: File[] = [];
    let last: KnowledgeDocument | null = null;
    const pending = [...files];
    try {
      for (let i = 0; i < pending.length; i++) {
        if (stopUpload.current) {
          failed.push(...pending.slice(i));
          break;
        }
        const file = pending[i];
        setUploadProgress(`${i + 1}/${pending.length} · ${file.name}`);
        try {
          const result = await api.uploadKnowledgeDocument(file, uploadCategory, taskId, { forceOCR, ocrLanguage });
          last = result;
          if (result.reused) reused++;
          else count++;
        } catch (e) {
          failed.push(file);
          setUploadErrors((old) => [...old, `${file.name}: ${(e as Error).message}`]);
        }
      }
      setFiles(failed);
      if (input.current) input.current.value = "";
      if (last) {
        clearSelection();
        setSelected(last);
        refresh();
      }
      const reuseNote = reused ? tr("；复用已有文档 ", "; reused existing ") + reused : "";
      setUploadProgress(
        `${tr("新增 ", "Added ") + count}/${pending.length}${reuseNote}${failed.length ? tr("；未完成 ", "; remaining ") + failed.length : ""}`,
      );
      if (count + reused > 0) toast.success(tr("新增文档：", "Documents added: ") + count + reuseNote);
    } finally {
      setBusy(false);
    }
  }
  async function remove() {
    if (!selected || !canEdit || busy) return;
    setBusy(true);
    setError("");
    try {
      await api.deleteKnowledgeDocument(selected.id, taskId);
      clearSelection();
      refresh();
      toast.success(tr("文档已删除", "Document deleted"));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{taskId ? tr("任务知识库", "Task knowledge") : tr("全局文档库", "Global documents")}</CardTitle>
        <CardDescription>
          {taskId
            ? tr(
                "仅属于此任务的资料随任务归档。可同时检索全局文档；全局资料在此只读。",
                "Task documents follow the task archive. Optionally search global documents; global entries are read-only here.",
              )
            : tr(
                "管理自有资料，与内置只读知识库分开保存。本地检索，不需要模型或外部服务。",
                "Manage your documents separately from the bundled library. Local search requires no model or external service.",
              )}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {!taskId && <KnowledgeEmbeddingSettings onSaved={() => setEmbeddingRevision((n) => n + 1)} />}
        <form
          className="flex flex-wrap gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            clearSelection();
            setOffset(0);
            setFilters({ q: query.trim(), category: category.trim() });
          }}
        >
          <Input
            className="min-w-[160px] flex-1"
            aria-label={tr("搜索文档", "Search documents")}
            placeholder={tr("搜索标题、分类或正文", "Title, category or text")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            disabled={busy}
          />
          <Input
            className="w-36"
            aria-label={tr("分类筛选", "Category filter")}
            placeholder={tr("分类（可选）", "Category (optional)")}
            value={category}
            onChange={(e) => setCategory(e.target.value)}
            disabled={busy}
          />
          <Button disabled={busy || loading}>
            <SearchIcon />
            {tr("检索", "Search")}
          </Button>
          {taskId && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={includeGlobal}
                disabled={busy}
                onChange={(e) => {
                  clearSelection();
                  setOffset(0);
                  setIncludeGlobal(e.target.checked);
                }}
              />
              {tr("包含全局资料", "Include global")}
            </label>
          )}
          <Button
            type="button"
            variant="outline"
            disabled={busy}
            onClick={() => {
              clearSelection();
              setDraft(blank());
            }}
          >
            <PlusIcon />
            {tr("新建", "New document")}
          </Button>
        </form>
        <div className="flex flex-wrap items-center gap-2 rounded-md border p-3">
          <input
            ref={input}
            type="file"
            multiple
            accept=".txt,.md,.csv,.json,.docx,.pdf"
            disabled={busy}
            aria-label={tr("上传知识文档", "Upload knowledge documents")}
            className="min-w-0 flex-1 text-sm"
            onChange={(e) => {
              setFiles(Array.from(e.target.files ?? []));
              setUploadErrors([]);
              setUploadProgress("");
            }}
          />
          <Input
            className="w-36"
            aria-label={tr("上传分类", "Upload category")}
            placeholder={tr("分类（可选）", "Category (optional)")}
            value={uploadCategory}
            onChange={(e) => setUploadCategory(e.target.value)}
            disabled={busy}
          />
          <Button variant="outline" disabled={!files.length || busy} onClick={() => void upload()}>
            <UploadIcon />
            {tr("导入", "Import")}
            {files.length > 0 ? ` (${files.length})` : ""}
          </Button>
          {busy && files.length > 0 && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                stopUpload.current = true;
              }}
            >
              {tr("停止后续导入", "Stop after current file")}
            </Button>
          )}
          <p className="text-muted-foreground w-full text-xs">
            TXT / MD / CSV / JSON / DOCX / PDF ·{" "}
            {tr(
              "单文件最大 8 MiB，文本最大 4 MiB；PDF 需要本机 Poppler；扫描件自动尝试本机 Tesseract",
              "8 MiB per file, 4 MiB extracted text; PDF needs local Poppler; scanned files try local Tesseract",
            )}
          </p>
          <div className="flex w-full flex-wrap items-center gap-3 text-xs">
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={forceOCR}
                disabled={busy}
                onChange={(e) => setForceOCR(e.target.checked)}
              />
              {tr("PDF 强制 OCR（混合或扫描文档）", "Force PDF OCR (mixed or scanned documents)")}
            </label>
            <label className="flex items-center gap-2">
              {tr("OCR 语言", "OCR language")}
              <select
                className="bg-background rounded-md border p-1"
                value={ocrLanguage}
                disabled={busy}
                onChange={(e) => setOCRLanguage(e.target.value)}
              >
                <option value="eng">English</option>
                <option value="chi_sim+eng">简体中文 + English</option>
                <option value="chi_tra+eng">繁體中文 + English</option>
              </select>
            </label>
          </div>
          <p className="text-muted-foreground w-full text-xs">
            {tr(
              "OCR 需要本机 pdfinfo、pdftoppm、Tesseract 及所选语言包，识别结果可能有误；不上传至外部服务。",
              "OCR requires local pdfinfo, pdftoppm, Tesseract and the selected language packs. Recognition may contain errors; no external upload.",
            )}
          </p>
          {uploadProgress && (
            <p role="status" className="w-full text-xs">
              {uploadProgress}
            </p>
          )}
          {uploadErrors.length > 0 && (
            <div role="alert" className="text-destructive w-full space-y-1 text-xs">
              {uploadErrors.map((msg, i) => (
                <p key={i}>{msg}</p>
              ))}
            </div>
          )}
        </div>
        <KnowledgeBatchIndex
          key={taskId ?? "global"}
          taskId={taskId}
          configRevision={embeddingRevision}
          onComplete={() => {
            setEmbeddingRevision((n) => n + 1);
            refresh();
          }}
        />
        {error && (
          <p role="alert" className="text-destructive text-sm">
            {error}
          </p>
        )}
        <div className="grid gap-4 lg:grid-cols-[minmax(220px,1fr)_2fr]">
          <div className="space-y-2">
            {loading ? (
              <p className="text-muted-foreground text-sm">{tr("加载中…", "Loading…")}</p>
            ) : items.length === 0 ? (
              <p className="text-muted-foreground text-sm">{tr("暂无匹配文档", "No matching documents")}</p>
            ) : (
              items.map((doc) => (
                <button
                  type="button"
                  key={doc.id}
                  disabled={busy}
                  className="hover:bg-muted block w-full rounded-md border p-3 text-left"
                  onClick={() => void open(doc)}
                >
                  <div className="text-sm font-medium break-words">{doc.title}</div>
                  <div className="text-muted-foreground mt-1 text-xs">
                    {doc.task_id ? tr("任务", "Task") : tr("全局", "Global")}
                    {doc.category ? ` · ${doc.category}` : ""}
                  </div>
                  <p className="text-muted-foreground mt-1 line-clamp-2 text-xs break-words">{doc.content}</p>
                </button>
              ))
            )}
            <div className="flex gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={loading || busy || offset === 0}
                onClick={() => setOffset((n) => Math.max(0, n - 50))}
              >
                {tr("上一页", "Previous")}
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={loading || busy || !more}
                onClick={() => setOffset((n) => n + 50)}
              >
                {tr("下一页", "Next")}
              </Button>
            </div>
          </div>
          {draft ? (
            <div className="min-w-0 space-y-3 rounded-md border p-3">
              <Input
                aria-label={tr("文档标题", "Document title")}
                placeholder={tr("标题", "Title")}
                value={draft.title}
                onChange={(e) => setDraft({ ...draft, title: e.target.value })}
                disabled={busy}
              />
              <Input
                aria-label={tr("文档分类", "Document category")}
                placeholder={tr("分类", "Category")}
                value={draft.category}
                onChange={(e) => setDraft({ ...draft, category: e.target.value })}
                disabled={busy}
              />
              <Textarea
                aria-label={tr("文档正文", "Document text")}
                placeholder={tr("文档正文", "Document text")}
                rows={12}
                value={draft.content}
                onChange={(e) => setDraft({ ...draft, content: e.target.value })}
                disabled={busy}
              />
              <div className="flex gap-2">
                <Button disabled={busy || !draft.title.trim() || !draft.content.trim()} onClick={() => void save()}>
                  {tr("保存", "Save")}
                </Button>
                <Button variant="outline" disabled={busy} onClick={() => setDraft(null)}>
                  {tr("取消", "Cancel")}
                </Button>
              </div>
            </div>
          ) : selected ? (
            <article className="min-w-0 space-y-3 rounded-md border p-3">
              <h3 className="text-lg font-semibold break-words">{selected.title}</h3>
              <p className="text-muted-foreground text-xs">
                {selected.task_id ? tr("任务文档", "Task document") : tr("全局文档", "Global document")} ·{" "}
                {selected.category || tr("未分类", "Uncategorized")}
                {selected.source_filename ? ` · ${selected.source_filename}` : ""}
              </p>
              {canEdit && (
                <div className="flex flex-wrap gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={busy}
                    onClick={() => {
                      setDeleting(false);
                      setDraft({
                        id: selected.id,
                        title: selected.title,
                        category: selected.category,
                        content: selected.content ?? "",
                      });
                    }}
                  >
                    {tr("编辑", "Edit")}
                  </Button>
                  {!deleting ? (
                    <Button variant="ghost" size="sm" disabled={busy} onClick={() => setDeleting(true)}>
                      {tr("删除", "Delete")}
                    </Button>
                  ) : (
                    <>
                      <Button variant="destructive" size="sm" disabled={busy} onClick={() => void remove()}>
                        {tr("确认删除", "Confirm deletion")}
                      </Button>
                      <Button variant="outline" size="sm" disabled={busy} onClick={() => setDeleting(false)}>
                        {tr("取消", "Cancel")}
                      </Button>
                    </>
                  )}
                </div>
              )}
              {canEdit && (
                <KnowledgeIndexControl
                  key={`${selected.id}:${selected.updated_at}:${embeddingRevision}`}
                  documentId={selected.id}
                  taskId={taskId}
                />
              )}
              <pre className="max-h-[65vh] overflow-auto text-sm leading-6 break-words whitespace-pre-wrap">
                {selected.content}
              </pre>
            </article>
          ) : (
            <p className="text-muted-foreground text-sm">
              {tr("选择文档查看正文，或创建新资料。", "Select a document to view its text, or create one.")}
            </p>
          )}
        </div>
        <section className="space-y-3 rounded-md border p-3">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="flex-1 text-sm font-medium">{tr("智能体检索历史", "Agent retrieval history")}</h3>
            <Button size="sm" variant="outline" disabled={historyBusy} onClick={() => void loadHistory()}>
              {historyBusy
                ? tr("读取中…", "Loading…")
                : history
                  ? tr("刷新", "Refresh")
                  : tr("查看历史", "View history")}
            </Button>
            {history && (
              <Button size="sm" variant="ghost" disabled={historyBusy} onClick={() => setHistory(null)}>
                {tr("收起", "Collapse")}
              </Button>
            )}
          </div>
          <p className="text-muted-foreground text-xs">
            {tr(
              "最近 50 次本作用域的检索，保存关键词和命中来源，不保存文档正文。",
              "Last 50 searches in this scope, with queries and source references, not document bodies.",
            )}
          </p>
          {historyError && (
            <p role="alert" className="text-destructive text-sm">
              {historyError}
            </p>
          )}
          {history?.length === 0 && (
            <p className="text-muted-foreground text-sm">{tr("暂无检索记录", "No retrievals yet")}</p>
          )}
          {history && (
            <div className="max-h-[48vh] space-y-2 overflow-auto">
              {history.map((entry) => (
                <article key={entry.id} className="space-y-1 rounded-md border p-2">
                  <div className="text-muted-foreground flex flex-wrap items-center gap-2 text-xs">
                    <span>{entry.agent_key || tr("未知智能体", "Unknown agent")}</span>
                    <span>{new Date(entry.created_at).toLocaleString()}</span>
                    {entry.degraded && <span>{tr("降级检索", "Degraded retrieval")}</span>}
                  </div>
                  <p className="text-sm font-medium break-words">{entry.query}</p>
                  <p className="text-muted-foreground text-xs">
                    {tr("命中", "Hits")}：{entry.hits.length}
                  </p>
                  {entry.hits.map((hit) => (
                    <div key={`${hit.scope}:${hit.id}`} className="text-xs break-words">
                      {hit.scope === "bundled"
                        ? tr("内置", "Bundled")
                        : hit.scope === "global"
                          ? tr("全局", "Global")
                          : tr("任务", "Task")}{" "}
                      · {hit.title} <span className="text-muted-foreground">#{hit.id}</span>
                    </div>
                  ))}
                </article>
              ))}
            </div>
          )}
        </section>
      </CardContent>
    </Card>
  );
}
