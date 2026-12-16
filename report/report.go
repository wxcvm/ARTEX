// Package report renders a deliverable Markdown report from the exploration
// graph: confirmed findings (with severity/evidence) (docs §15 P5).
package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
)

// Input bundles what the report needs.
type Input struct {
	Title       string
	Goal        string
	GeneratedAt time.Time
	AssetCounts map[string]int
	Findings    []*db.Node
	Coverage    *db.CoverageLedger // nil when the task's coverage feature is off

	// Quality carries the standalone findings-row data (poe level, verification
	// state, the two attestations, both evidence versions and the reporter-written
	// body) keyed by finding node id, from the report's single quality lookup. The
	// exploration node payload has none of it; without this map every finding would
	// render as an unqualified claim.
	//
	// Three states, deliberately distinct: an empty but non-nil map means the task
	// has no standalone rows (nothing was assessed); a nil map means the lookup
	// failed, which says nothing about the findings themselves; an entry means the
	// row exists. Collapsing failure into absence would turn a database error into a
	// statement about the finding.
	Quality map[int64]db.FindingQuality

	// Traffic carries the bound traffic evidence per finding node id. It is nil
	// when the caller did not load bindings (pg-less deployments), which renders
	// no evidence section rather than claiming none exists.
	Traffic map[int64]*db.FindingTraffic

	// ToolUsage records the task's tool calls. A nil slice with Unavailable=false
	// renders nothing; a failed lookup renders the explicit unavailable notice.
	ToolUsage            []db.ReportToolUsage
	ToolUsageUnavailable bool

	// Details carries the standalone finding row per finding node id. The row
	// holds recorded reproduction steps and screenshot metadata that the
	// exploration payload does not carry.
	Details map[int64]*db.DBFinding
}

// reportMaxGaps caps the coverage gap list of the report; the rest is counted.
const reportMaxGaps = 200

type findingView struct {
	NodeID    int64
	VulnClass string
	Name      string
	Severity  string
	Summary   string
	PoC       string
	Status    string  // triage label mirrored onto the node ("" when never triaged)
	Q         Quality // proof-strength fields grafted from the standalone row

	Reproduction db.Reproduction // structured reproduction recipe from the node payload
}

func parseFinding(n *db.Node) findingView {
	var p struct {
		VulnClass string `json:"vulnclass"`
		Name      string `json:"name"`
		Severity  string `json:"severity"`
		Summary   string `json:"summary"`
		Status    string `json:"status"`
		Evidence  struct {
			PoC string `json:"poc"`
		} `json:"evidence"`
		Reproduction db.Reproduction `json:"reproduction"`
	}
	_ = json.Unmarshal(n.Payload, &p)
	return findingView{VulnClass: p.VulnClass, Name: p.Name, Severity: p.Severity, Summary: p.Summary, PoC: p.Evidence.PoC, Status: p.Status, Reproduction: p.Reproduction}
}

var sevRank = map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}

// severityRank orders a severity for the report and the exports: critical
// first, then high, medium and low. Anything else (empty, "info", a free-text
// label the model wrote) goes after low, as the findings list orders it in SQL.
func severityRank(s string) int {
	if r, ok := sevRank[strings.ToLower(strings.TrimSpace(s))]; ok {
		return r
	}
	return len(sevRank)
}

// severityKey normalizes a severity to a known bucket, or "unknown".
func severityKey(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	if _, ok := sevRank[v]; ok {
		return v
	}
	return "unknown"
}

// Markdown renders the report in English (the historical default).
func Markdown(in Input) string {
	return markdown(in, "en")
}

// MarkdownLocalized renders the task report with localized fixed headings.
// Evidence bodies, finding titles and custom report text are never translated.
func MarkdownLocalized(in Input, locale string) string {
	if locale != "zh-CN" && locale != "zh-TW" {
		return Markdown(in)
	}
	return markdown(in, locale)
}

func markdown(in Input, locale string) string {
	tr := func(zh, en string) string { return reportText(locale, zh, en) }
	var b strings.Builder
	fmt.Fprintf(&b, tr("# 安全测试报告 — %s\n\n", "# Penetration Test Report — %s\n\n"), nz(in.Title, tr("未命名任务", "Unnamed task")))
	fmt.Fprintf(&b, tr("- **任务目标**: %s\n", "- **Task goal**: %s\n"), nz(in.Goal, tr("（未指定）", "(unspecified)")))
	fmt.Fprintf(&b, tr("- **生成时间**: %s\n\n", "- **Generated at**: %s\n\n"), in.GeneratedAt.Format("2006-01-02 15:04:05"))

	// A finding triaged as false positive, duplicate or ignored is not a
	// vulnerability of this task (the same rule as findings_total and goal
	// proof), so the deliverable neither counts nor lists it.
	fs := make([]findingView, 0, len(in.Findings))
	included := make(map[int64]bool, len(in.Findings))
	excluded := 0
	for _, n := range in.Findings {
		v := parseFinding(n)
		v.NodeID = n.ID
		v.Q = qualityFromRows(n.ID, in.Quality)
		status := v.Status
		// getReport reads the standalone rows after the nodes. A triage edit
		// between those reads leaves the node snapshot's status out of date.
		if row, ok := in.Quality[n.ID]; ok && strings.TrimSpace(row.Status) != "" {
			status = row.Status
		}
		if db.FindingStatusInvalidatesGoal(status) {
			excluded++
			continue
		}
		included[n.ID] = true
		fs = append(fs, v)
	}

	// summary
	fmt.Fprintf(&b, "%s\n\n", tr("## 摘要", "## Summary"))
	fmt.Fprintf(&b, tr("- 已确认发现: **%d**\n", "- Confirmed findings: **%d**\n"), len(fs))
	if excluded > 0 {
		fmt.Fprintf(&b, tr("- 经分诊排除（误报、重复或忽略）: %d\n", "- Left out after triage (false positive, duplicate or ignored): %d\n"), excluded)
	}
	fmt.Fprintf(&b, "%s", tr("- 资产: ", "- Assets: "))
	var types []string
	for t := range in.AssetCounts {
		types = append(types, t)
	}
	sort.Strings(types)
	for i, t := range types {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %d", t, in.AssetCounts[t])
	}
	b.WriteString("\n\n")

	writeReportToolUsage(&b, in.ToolUsage, in.ToolUsageUnavailable, "en")

	// findings
	fmt.Fprintf(&b, "%s\n\n", tr("## 漏洞发现", "## Findings"))
	if len(fs) == 0 {
		b.WriteString(tr("_本次未确认漏洞。_\n\n", "_No vulnerabilities confirmed this time._\n\n"))
	} else {
		sort.SliceStable(fs, func(i, j int) bool { return severityRank(fs[i].Severity) < severityRank(fs[j].Severity) })
		for i, f := range fs {
			fmt.Fprintf(&b, "### %d. [%s] %s\n\n", i+1, strings.ToUpper(nz(f.Severity, "info")), nz(f.Name, nz(f.VulnClass, tr("未分类", "Uncategorized"))))
			fmt.Fprintf(&b, "%s\n\n", nz(f.Summary, ""))
			b.WriteString(qualityBullets(f.Q, true)) // honest proof strength, including its gaps
			if f.PoC != "" {
				fmt.Fprintf(&b, "**PoC / Evidence:**\n\n%s\n", fencedBlock(f.PoC))
			}
			b.WriteString(qualityNarrative(f.Q)) // why it holds / what failed, only when written
			// The same warning, from the same helper, that the findings export prints: a
			// report written against older evidence is stale on both surfaces or on neither.
			b.WriteString(staleReportNotice(f.Q.ReportStale()))
			b.WriteString(detailedReport(f.Q.Report, "**Detailed report:**"))
			b.WriteString(reproductionSection(f.Reproduction))
			if d := in.Details[f.NodeID]; d != nil {
				b.WriteString(findingReproductionMarkdown(d, "en", "**Recorded reproduction steps:**"))
			}
		}
	}

	if len(in.Traffic) > 0 {
		b.WriteString(tr("## 关联流量证据\n\n", "## Related Traffic Evidence\n\n"))
		for _, n := range in.Findings {
			if !included[n.ID] {
				continue
			}
			ft := in.Traffic[n.ID]
			if ft == nil || len(ft.Bindings) == 0 {
				continue
			}
			fmt.Fprintf(&b, tr("### 发现 #%d\n\n", "### Finding #%d\n\n"), n.ID)
			for _, binding := range ft.Bindings {
				line := fmt.Sprintf(tr("- 绑定 #%d", "- binding #%d"), binding.ID)
				if binding.Role != "" {
					line += " (" + binding.Role + ")"
				}
				if binding.Snapshot.SourceTrafficID != "" {
					line += tr(" 流量 ", " traffic ") + binding.Snapshot.SourceTrafficID
				}
				if binding.Note != "" {
					line += ": " + binding.Note
				}
				b.WriteString(line + "\n")
			}
			b.WriteString("\n")
		}
	}

	if c := in.Coverage; c != nil {
		fmt.Fprintf(&b, "%s\n\n", tr("## 覆盖缺口", "## Coverage gaps"))
		if c.Completeness != nil {
			fmt.Fprintf(&b, tr("- **完整性**: %s. %s\n", "- **Completeness**: %s. %s\n"), c.Completeness.State, c.Completeness.Caveat)
		}
		fmt.Fprintf(&b, tr("- 台账条目: %d，未关闭缺口: %d\n", "- Ledger entries: %d, open gaps: %d\n"), len(c.Entries), len(c.Gaps))
		for i, g := range c.Gaps {
			if i == reportMaxGaps {
				fmt.Fprintf(&b, tr("- 另有 %d 项（见覆盖 API）\n", "- and %d more (see the coverage API)\n"), len(c.Gaps)-reportMaxGaps)
				break
			}
			fmt.Fprintf(&b, "- %s\n", g)
		}
		b.WriteString("\n")
	}

	return b.String()
}

func nz(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func reportText(locale, zh, en string) string {
	if locale == "en" {
		return en
	}
	if locale == "zh-TW" {
		return traditionalReportText.Replace(zh)
	}
	return zh
}

// ReportLocale normalizes a requested report language: English and Traditional
// Chinese are honored, everything else falls back to Simplified Chinese.
func ReportLocale(value string) string {
	if value == "en" || value == "zh-TW" {
		return value
	}
	return "zh-CN"
}

func reportSeverity(locale, value string) string {
	if value == "unknown" {
		return reportText(locale, "未知", "Unknown")
	}
	if locale == "en" {
		return strings.ToUpper(value)
	}
	if label, ok := map[string]string{"critical": "严重", "high": "高危", "medium": "中危", "low": "低危", "info": "信息"}[value]; ok {
		return reportText(locale, label, label)
	}
	return value
}

func reportAssetLabel(locale, value string) string {
	if locale == "en" {
		return value
	}
	if label, ok := map[string]string{"root_domain": "根域名", "subdomain": "子域名", "ip": "IP", "app": "应用", "service": "服务", "endpoint": "接口"}[value]; ok {
		return reportText(locale, label, label)
	}
	return value
}

// taskFindingStatus does not guess a triage state when metadata is absent.
func taskFindingStatus(locale, status string) string {
	if !db.ValidFindingStatus(status) {
		return reportText(locale, "未知", "Unknown")
	}
	if locale == "en" {
		return status
	}
	label := map[string]string{
		db.FindingPending: "待确认", db.FindingInProgress: "处理中",
		db.FindingConfirmed: "已确认", db.FindingResolved: "已解决",
		db.FindingFixed: "已修复", db.FindingFalsePositive: "误报",
		db.FindingIgnored: "已忽略", db.FindingDuplicate: "重复",
		db.FindingRiskAccepted: "风险已接受",
	}[status]
	return reportText(locale, label, label)
}

// Only fixed report presentation strings pass through this replacer, never evidence.
var traditionalReportText = strings.NewReplacer(
	"安全测试", "安全測試",
	"漏洞发现", "漏洞發現",
	"符合条件", "符合條件",
	"处理中", "處理中",
	"已解决", "已解決",
	"已修复", "已修復",
	"状态码", "狀態碼",
	"二进制", "二進位",
	"发现", "發現",
	"报告", "報告",
	"任务", "任務",
	"目标", "目標",
	"时间", "時間",
	"收录", "收錄",
	"范围", "範圍",
	"确认", "確認",
	"资产", "資產",
	"当前", "目前",
	"没有", "沒有",
	"记录", "記錄",
	"问题", "問題",
	"分类", "分類",
	"状态", "狀態",
	"证据", "證據",
	"测试", "測試",
	"验证", "驗證",
	"事项", "事項",
	"类别", "類別",
	"检查", "檢查",
	"严重", "嚴重",
	"信息", "資訊",
	"应用", "應用",
	"服务", "服務",
	"误报", "誤報",
	"重复", "重複",
	"风险", "風險",
	"汇总", "彙總",
	"数量", "數量",
	"详情", "詳情",
	"类型", "類型",
	"详细", "詳細",
	"关联", "關聯",
	"变更", "變更",
	"顺序", "順序",
	"展示", "呈現",
	"说明", "說明",
	"推断", "推斷",
	"复现", "重現",
	"步骤", "步驟",
	"请求", "請求",
	"响应", "回應",
	"报文", "訊息",
	"观察", "觀察",
	"截图", "截圖",
	"图注", "圖說",
	"查看", "檢視",
	"图片", "圖片",
	"导出", "匯出",
	"评估", "評估",
	"委托", "委託",
	"编制", "編製",
	"级别", "級別",
	"等级", "等級",
	"适用", "適用",
	"目录", "目錄",
	"页码", "頁碼",
	"附录", "附錄",
	"来源", "來源",
	"继承", "繼承",
	"暂无", "暫無",
	"发生", "發生",
	"正文", "內文",
	"展开", "展開",
	"预览", "預覽",
	"截断", "截斷",
	"下载", "下載",
	"复测", "複測",
	"结论", "結論",
	"给出", "給出",
	"备注", "備註",
	"错误", "錯誤",
	"关系", "關係",
	"仅", "僅",
	"无", "無",
	"图", "圖",
	"请", "請",
	"并", "並",
	"与", "與",
	"这", "這",
	"为", "為",
	"头", "標頭",
	"总", "總",
	"个", "個",
	"观", "觀",
	"据", "據",
	"处", "處",
	"类", "類",
	"数", "數",
	"统", "統",
	"输", "輸",
	"写", "寫",
	"读", "讀",
	"实", "實",
	"现", "現",
	"发", "發",
	"开", "開",
	"关", "關",
	"启", "啟",
	"项", "項",
	"标", "標",
	"识", "識",
	"换", "換",
	"动", "動",
	"态", "態",
	"结", "結",
	"复", "復",
)
