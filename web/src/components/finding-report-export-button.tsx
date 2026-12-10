"use client";

import * as React from "react";

import { DownloadIcon, Loader2Icon } from "lucide-react";
import { toast } from "sonner";

import { ReportTemplateSelect } from "@/components/report-template-manager";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { getToken } from "@/lib/api-fetch";
import { downloadFilename } from "@/lib/download-filename";
import { buildFindingReportMarkdown, collectFindingReport, findingReportFilename } from "@/lib/finding-report-export";
import { uiText } from "@/lib/ui-locale";
import { useUiLocale } from "@/lib/ui-locale.client";

export function FindingReportExportButton({ findingId, contextTask }: { findingId: string; contextTask?: string }) {
  const locale = useUiLocale();
  const tr = (zh: string, en: string) => uiText(locale, zh, en);
  const [loading, setLoading] = React.useState(false);
  const [template, setTemplate] = React.useState("");
  const busy = React.useRef(false);

  async function exportMarkdown() {
    if (busy.current) return;
    busy.current = true;
    setLoading(true);
    try {
      const data = await collectFindingReport(api, findingId, contextTask);
      const markdown = buildFindingReportMarkdown(data, locale);
      const url = URL.createObjectURL(new Blob([markdown], { type: "text/markdown;charset=utf-8" }));
      const link = document.createElement("a");
      link.href = url;
      link.download = findingReportFilename(data.finding);
      document.body.append(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      if (
        data.packets.some((p) => p.request.binary || p.response.binary || p.request.truncated || p.response.truncated)
      ) {
        toast.warning(
          tr("报告已导出；二进制或截断正文已注明", "Report exported; binary or truncated bodies are marked"),
        );
      } else {
        toast.success(tr("已导出漏洞 Markdown 报告", "Finding Markdown report exported"));
      }
    } catch (error) {
      toast.error(
        tr("导出失败：", "Export failed: ") + (error instanceof Error ? error.message : tr("请重试", "Please retry")),
      );
    } finally {
      busy.current = false;
      setLoading(false);
    }
  }

  async function exportWord() {
    if (busy.current) return;
    busy.current = true;
    setLoading(true);
    try {
      // The upstream export method dropped the single-finding Word format, so the
      // fork component keeps its own download path against the same endpoint.
      const params = new URLSearchParams({
        format: "docx",
        scope: "selected",
        ids: findingId,
        lang: locale,
        layout: "professional",
      });
      if (template) params.set("template", template);
      const token = getToken();
      const r = await fetch(`/api/exploration/findings/export?${params.toString()}`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!r.ok) throw new Error(`Export failed: ${r.status}`);
      const blob = await r.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = downloadFilename(r.headers.get("Content-Disposition") ?? "", `finding-report-${findingId}.docx`);
      document.body.append(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast.success(tr("Word 报告已导出", "Word report exported"));
    } catch (error) {
      toast.error(
        tr("导出失败：", "Export failed: ") + (error instanceof Error ? error.message : tr("请重试", "Please retry")),
      );
    } finally {
      busy.current = false;
      setLoading(false);
    }
  }

  return (
    <>
      <Button variant="outline" size="sm" onClick={() => void exportMarkdown()} disabled={loading}>
        {loading ? <Loader2Icon className="animate-spin" /> : <DownloadIcon />}
        {tr("导出 Markdown", "Export Markdown")}
      </Button>
      <ReportTemplateSelect value={template} onChange={setTemplate} />
      <Button variant="outline" size="sm" onClick={() => void exportWord()} disabled={loading}>
        <DownloadIcon /> {tr("导出 Word", "Export Word")}
      </Button>
    </>
  );
}
