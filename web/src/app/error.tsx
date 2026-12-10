"use client";

export default function PageError({ reset }: { reset: () => void }) {
  return (
    <main
      className="bg-background text-foreground flex min-h-dvh flex-col items-center justify-center gap-4 p-6 text-center"
      role="alert"
    >
      <h1 className="text-xl font-semibold">ARTEX 页面暂时无法显示</h1>
      <p className="text-muted-foreground max-w-lg text-sm">
        页面渲染发生异常。可以重试当前页面；如果仍然无法恢复，请重新加载界面。
      </p>
      <div className="flex flex-wrap justify-center gap-3">
        <button type="button" onClick={reset} className="bg-primary text-primary-foreground rounded-md px-4 py-2">
          重试
        </button>
        <button type="button" onClick={() => window.location.reload()} className="rounded-md border px-4 py-2">
          重新加载界面
        </button>
      </div>
    </main>
  );
}
