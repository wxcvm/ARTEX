"use client";

import * as React from "react";

import Link from "next/link";

import { BookOpenIcon, SearchIcon, XIcon } from "lucide-react";

import { Markdown } from "@/components/markdown";
import { Input } from "@/components/ui/input";
import { uiText } from "@/lib/ui-locale";
import { useUiLocale } from "@/lib/ui-locale.client";
import { guideLinks, guideSlug, parseGuide } from "@/lib/user-guide";

const quickStart = [
  { title: "四步配置引导", heading: "0. 新手四步引导", page: "/welcome" },
  { title: "连接 AI 模型", heading: "5.1 创建模型 Profile", page: "/system/llm" },
  { title: "创建并运行任务", heading: "6.1 创建任务", page: "/function/tasks" },
  { title: "查看任务结果", heading: "6.3 任务详情页逐项看", page: "/function/tasks" },
  { title: "复核与导出发现", heading: "8.2 从 Findings 批量导出", page: "/function/findings" },
];

// Upstream Markdown renders every link with target="_blank", which would send
// in-page anchors to a new tab. Intercept them at the page level and scroll to
// the section instead — the fork's old Markdown supported this internally.
function scrollToAnchor(event: React.MouseEvent<HTMLElement>) {
  const anchor = (event.target as HTMLElement).closest('a[href^="#"]');
  if (!anchor) return;
  const id = decodeURIComponent(anchor.getAttribute("href")?.slice(1) ?? "");
  const target = id ? document.getElementById(id) : null;
  if (!target) return;
  event.preventDefault();
  target.scrollIntoView({ behavior: "smooth", block: "start" });
}

// The source text is embedded when Next.js statically builds /help. No API
// request or second document copy is required at runtime.
export function UserGuide({ markdown }: { markdown: string }) {
  const locale = useUiLocale();
  const tr = (zh: string, en: string) => uiText(locale, zh, en);
  const [search, setSearch] = React.useState("");
  const guide = React.useMemo(() => parseGuide(markdown), [markdown]);
  const sections = React.useMemo(
    () =>
      guide.sections
        .filter((section) => section.title !== "目录")
        .map((section) => ({ ...section, content: guideLinks(section.content) })),
    [guide],
  );
  const query = search.trim().toLocaleLowerCase();
  const visible = query
    ? sections.filter((section) => `${section.title} ${section.content}`.toLocaleLowerCase().includes(query))
    : sections;

  return (
    <main className="mx-auto flex w-full max-w-5xl flex-col gap-6 px-4 py-5 sm:px-6" onClick={scrollToAnchor}>
      <header className="space-y-2">
        <div className="flex items-center gap-2">
          <BookOpenIcon className="text-primary size-6" />
          <h1 className="text-2xl font-semibold">{tr("ARTEX 中文使用指南", "ARTEX Chinese user guide")}</h1>
        </div>
        <p className="text-muted-foreground text-sm">
          {tr(
            "安装部署、模型配置、任务操作、Skills、报告与常见问题。内容在构建时直接取自仓库文档。",
            "Installation, model setup, tasks, Skills, reports and troubleshooting. The original Chinese guide is embedded at build time.",
          )}
        </p>
        <a
          className="text-primary text-sm underline underline-offset-2"
          target="_blank"
          rel="noreferrer"
          href="https://github.com/wxcvm/ARTEX/blob/main/docs/USER_GUIDE_ZH.md"
        >
          {tr("在 GitHub 查看原始手册", "View original guide on GitHub")}
        </a>
      </header>

      <label className="relative block max-w-xl">
        <SearchIcon className="text-muted-foreground absolute top-1/2 left-3 size-4 -translate-y-1/2" />
        <Input
          aria-label={tr("搜索使用指南", "Search user guide")}
          placeholder={tr("搜索安装、任务、模型、MCP、报错……", "Search installation, tasks, models, MCP, errors…")}
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          className="pr-9 pl-9"
        />
        {search && (
          <button
            type="button"
            aria-label={tr("清除搜索", "Clear search")}
            onClick={() => setSearch("")}
            className="text-muted-foreground hover:text-foreground absolute top-1/2 right-3 -translate-y-1/2"
          >
            <XIcon className="size-4" />
          </button>
        )}
      </label>

      {!query && (
        <>
          <div className="bg-card rounded-lg border p-4">
            <Markdown text={guideLinks(guide.introduction)} />
          </div>
          <nav aria-label={tr("首次使用的操作路线", "Getting started route")} className="bg-card rounded-lg border p-4">
            <h2 className="mb-3 text-base font-semibold">
              {tr("第一次使用：按顺序完成", "First use: follow these steps")}
            </h2>
            <ol className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {quickStart.map((step, index) => (
                <li key={step.title} className="flex items-start gap-3 rounded-md border p-3">
                  <span className="bg-muted flex size-7 shrink-0 items-center justify-center rounded-full text-xs font-semibold">
                    {index + 1}
                  </span>
                  <div className="flex min-w-0 flex-col gap-1">
                    <span className="text-sm font-medium">
                      {locale === "en"
                        ? [
                            "Four-step setup",
                            "Connect AI",
                            "Create and run tasks",
                            "View task results",
                            "Review and export findings",
                          ][index]
                        : step.title}
                    </span>
                    <a className="text-primary text-xs hover:underline" href={`#${guideSlug(step.heading)}`}>
                      {tr("查看操作步骤", "View steps")}
                    </a>
                    {step.page && (
                      <Link className="text-muted-foreground text-xs underline underline-offset-2" href={step.page}>
                        {tr("打开功能页面", "Open feature page")}
                      </Link>
                    )}
                  </div>
                </li>
              ))}
            </ol>
          </nav>
          <nav aria-label={tr("指南章节目录", "Guide contents")} className="bg-card rounded-lg border p-4">
            <h2 className="mb-3 text-base font-semibold">{tr("章节导航", "Sections")}</h2>
            <div className="grid gap-2 sm:grid-cols-2">
              {sections.map((section) => (
                <a key={section.id} href={`#${section.id}`} className="text-primary text-sm hover:underline">
                  {section.title}
                </a>
              ))}
            </div>
          </nav>
        </>
      )}

      {query && (
        <p aria-live="polite" className="text-muted-foreground text-sm">
          {tr(`匹配到 ${visible.length} 个章节`, `${visible.length} matching sections`)}
        </p>
      )}

      {visible.length ? (
        visible.map((section) => (
          <section
            key={section.id}
            id={section.id}
            className="bg-card scroll-mt-20 space-y-4 rounded-lg border p-4 sm:p-6"
          >
            <h2 className="text-lg font-semibold">{section.title}</h2>
            <Markdown text={section.content} />
          </section>
        ))
      ) : (
        <div className="text-muted-foreground rounded-lg border p-8 text-center text-sm">
          {tr(
            "没有找到匹配内容。试试“模型”、“任务”或“安装”。",
            "No matching content. Try the Chinese terms 模型, 任务 or 安装.",
          )}
        </div>
      )}
    </main>
  );
}
