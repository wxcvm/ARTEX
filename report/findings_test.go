package report

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// readCSV 剥掉 BOM 后按标准 CSV 解析全部记录。
func readCSV(t *testing.T, raw []byte) [][]string {
	t.Helper()
	if !bytes.HasPrefix(raw, []byte("\xEF\xBB\xBF")) {
		t.Fatalf("missing UTF-8 BOM")
	}
	recs, err := csv.NewReader(bytes.NewReader(raw[len("\xEF\xBB\xBF"):])).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	return recs
}

// csvHeader maps a header name to its column index so the tests follow the
// implementation's column order instead of hard-coding positions.
func csvHeader(t *testing.T, header []string) map[string]int {
	t.Helper()
	idx := make(map[string]int, len(header))
	for i, name := range header {
		idx[name] = i
	}
	return idx
}

// 正常导出:表头 + 按严重等级降序的行,字段原样落格。
func TestFindingsCSVNormal(t *testing.T) {
	now := time.Date(2026, 9, 12, 10, 0, 0, 0, time.UTC)
	fs := []*db.DBFinding{
		{ID: 2, Name: "普通漏洞", VulnClass: "xss", Severity: "low", Status: "confirmed", TaskDescription: "任务B", Summary: "摘要", CreatedAt: now},
		{ID: 1, Name: "严重漏洞", VulnClass: "sqli", Severity: "critical", Status: "pending", TaskDescription: "任务A", Summary: "概述", CreatedAt: now.Add(-time.Hour), TrafficBindings: []db.FindingTrafficBinding{{ID: 7}, {ID: 9}}},
	}
	recs := readCSV(t, FindingsCSV(fs))
	if len(recs) != 3 {
		t.Fatalf("want 3 records (header + 2 rows), got %d", len(recs))
	}
	h := csvHeader(t, recs[0])
	for _, name := range []string{"ID", "Name", "Class", "Severity", "Status", "Report Stage", "Task", "Found At", "Summary", "Traffic Evidence Count", "Traffic Evidence IDs"} {
		if _, ok := h[name]; !ok {
			t.Fatalf("missing header %q in %v", name, recs[0])
		}
	}
	// critical 排在 low 前。
	if recs[1][h["ID"]] != "1" || recs[1][h["Name"]] != "严重漏洞" || recs[1][h["Severity"]] != "critical" {
		t.Fatalf("unexpected first data row: %v", recs[1])
	}
	if recs[1][h["Traffic Evidence Count"]] != "2" || recs[1][h["Traffic Evidence IDs"]] != "7,9" {
		t.Fatalf("unexpected traffic columns: %v", recs[1])
	}
	if recs[2][h["ID"]] != "2" || recs[2][h["Name"]] != "普通漏洞" {
		t.Fatalf("unexpected second data row: %v", recs[2])
	}
}

// 公式注入:以 = + - @ 开头的字符串字段必须前置单引号。
func TestFindingsCSVFormulaEscape(t *testing.T) {
	fs := []*db.DBFinding{{
		ID: 1, Name: "=cmd|'/c calc'!A1", VulnClass: "+1+2", Severity: "-1+1",
		Status: "-2+3", TaskDescription: "@SUM(1)", Summary: "=HYPERLINK(\"http://evil\")",
		CreatedAt: time.Now(),
	}}
	recs := readCSV(t, FindingsCSV(fs))
	row := recs[1]
	h := csvHeader(t, recs[0])
	for _, name := range []string{"Name", "Class", "Severity", "Status", "Task", "Summary"} {
		col := h[name]
		if !strings.HasPrefix(row[col], "'") {
			t.Fatalf("col %q not quote-prefixed: %q", name, row[col])
		}
	}
	if row[h["Name"]] != "'=cmd|'/c calc'!A1" {
		t.Fatalf("unexpected name cell: %q", row[h["Name"]])
	}
	// 普通值不应被误加前缀。
	fs[0].Name = "正常名称"
	recs = readCSV(t, FindingsCSV(fs))
	if recs[1][h["Name"]] != "正常名称" {
		t.Fatalf("plain value got prefixed: %q", recs[1][h["Name"]])
	}
}

// 含逗号/引号的字段靠 CSV 引号规则往返;字段内 \r \n 必须被换成空格,
// 不能让一条记录断成多行。
func TestFindingsCSVCommaQuoteNewline(t *testing.T) {
	fs := []*db.DBFinding{{
		ID: 1, Name: "a,b\"c", Severity: "high",
		Summary:   "第一行\r\n第二行\n第三行\r第四行",
		CreatedAt: time.Now(),
	}}
	recs := readCSV(t, FindingsCSV(fs))
	if len(recs) != 2 {
		t.Fatalf("record broken by embedded newline: got %d records", len(recs))
	}
	h := csvHeader(t, recs[0])
	if recs[1][h["Name"]] != "a,b\"c" {
		t.Fatalf("comma/quote field round-trip failed: %q", recs[1][h["Name"]])
	}
	summary := recs[1][h["Summary"]]
	if strings.ContainsAny(summary, "\r\n") {
		t.Fatalf("summary still contains CR/LF: %q", summary)
	}
	// \r\n 是两个字符,各换成一个空格,故第一、二行之间有两个空格。
	if summary != "第一行  第二行 第三行 第四行" {
		t.Fatalf("unexpected sanitized summary: %q", summary)
	}
}

// 空列表:只有 BOM + 表头。
func TestFindingsCSVEmpty(t *testing.T) {
	recs := readCSV(t, FindingsCSV(nil))
	if len(recs) != 1 || recs[0][0] != "ID" {
		t.Fatalf("unexpected records for empty input: %v", recs)
	}
}
func TestFindingsMarkdownLocalized(t *testing.T) {
	md := FindingsMarkdownLocalized(nil, time.Unix(0, 0), "zh-CN")
	for _, want := range []string{"漏洞发现汇总报告", "摘要", "生成时间", "发现总数", "没有符合条件的漏洞"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in localized findings markdown:\n%s", want, md)
		}
	}
	if got := FindingsMarkdownLocalized(nil, time.Unix(0, 0), "en"); got != FindingsMarkdown(nil, time.Unix(0, 0)) {
		t.Fatal("en locale changed the upstream body")
	}
}
