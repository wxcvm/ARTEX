package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

// callArsenal 调用 arsenal_search 并返回文本内容（Result 的块拼回字符串）。
func callArsenal(t *testing.T, input string) string {
	t.Helper()
	ts := NewToolSet(nil, "")
	res, err := ts.arsenalSearch().Call(context.Background(), json.RawMessage(input), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	return blocksText(res.Content)
}

func TestArsenalSearchReturnsCatalog(t *testing.T) {
	out := callArsenal(t, `{"query":"mimikatz"}`)
	if !strings.Contains(out, "\"id\":\"mimikatz\"") {
		t.Fatalf("should find mimikatz, got: %s", out)
	}
	if !strings.Contains(out, "\"tier\":\"roe\"") {
		t.Fatalf("tier must be exposed for selection, got: %s", out)
	}
}

func TestArsenalSearchFilters(t *testing.T) {
	out := callArsenal(t, `{"category":"c2","max_noise":1}`)
	if !strings.Contains(out, "\"count\":") {
		t.Fatalf("expected a count field, got: %s", out)
	}
	if strings.Contains(out, "\"category\":\"exploit\"") {
		t.Fatalf("category filter leaked other categories: %s", out)
	}
}

func decodeArsenalRows(t *testing.T, out string) (int, []arsenalRow) {
	t.Helper()
	var got struct {
		Count     int          `json:"count"`
		Resources []arsenalRow `json:"resources"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode arsenal_search output: %v\n%s", err, truncateForLog(out))
	}
	return got.Count, got.Resources
}

func TestArsenalSearchExposesCapabilityMetadata(t *testing.T) {
	out := callArsenal(t, `{"query":"mimikatz"}`)
	count, rows := decodeArsenalRows(t, out)
	if count != 1 || len(rows) != 1 || rows[0].ID != "mimikatz" {
		t.Fatalf("expected mimikatz only, got count=%d rows=%+v", count, rows)
	}
	r := rows[0]
	if len(r.Covers) == 0 || r.Covers[0] != "LSASS credential dumping" {
		t.Fatalf("covers missing from search row: %+v", r)
	}
	if len(r.Requires) == 0 || len(r.Observables) == 0 || len(r.Falsifiers) == 0 {
		t.Fatalf("coverage metadata incomplete in search row: %+v", r)
	}
	for _, key := range []string{`"covers":[`, `"requires":[`, `"observables":[`, `"falsifiers":[`} {
		if !strings.Contains(out, key) {
			t.Fatalf("arsenal_search output must expose %s: %s", key, truncateForLog(out))
		}
	}
}

func TestArsenalSearchCapabilityFiltersAndText(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"capability", `{"capability":" KERBEROS ticket "}`, "mimikatz"},
		{"requires", `{"requires":"hash mode matching"}`, "hashcat"},
		{"observable", `{"observable":"LSASS process handle"}`, "mimikatz"},
		{"falsifier", `{"falsifier":"egress filtering blocks"}`, "chisel"},
		{"text over observables", `{"query":"potfile updates"}`, "hashcat"},
		{"text over falsifiers", `{"query":"wordlist and mask budget exhausted"}`, "hashcat"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			count, rows := decodeArsenalRows(t, callArsenal(t, tc.input))
			if count != 1 || len(rows) != 1 || rows[0].ID != tc.want {
				t.Fatalf("input %s: want %s only, got count=%d rows=%+v", tc.input, tc.want, count, rows)
			}
		})
	}

	out := callArsenal(t, `{"query":"LSASS","capability":"credential dumping","requires":"elevated","observable":"handle access","falsifier":"access is denied","category":"credential","max_noise":4,"limit":5}`)
	count, rows := decodeArsenalRows(t, out)
	if count != 1 || len(rows) != 1 || rows[0].ID != "mimikatz" {
		t.Fatalf("combined capability filters with legacy args failed: count=%d rows=%+v", count, rows)
	}
	count, _ = decodeArsenalRows(t, callArsenal(t, `{"capability":"kerberos ticket extraction","falsifier":"not a falsifier"}`))
	if count != 0 {
		t.Fatalf("contradictory filters should return no rows, got %d", count)
	}
}

func TestArsenalPlanExpands(t *testing.T) {
	out := callArsenal(t, `{"plan":"web-to-rce"}`)
	if !strings.Contains(out, "\"web-to-rce\"") || !strings.Contains(out, "\"gate\":\"approval\"") {
		t.Fatalf("plan expansion missing phases/gates: %s", truncateForLog(out))
	}
}

func TestArsenalPlanUnknown(t *testing.T) {
	ts := NewToolSet(nil, "")
	res, err := ts.arsenalSearch().Call(context.Background(), json.RawMessage(`{"plan":"nope"}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !strings.Contains(blocksText(res.Content), "没有能力链") {
		t.Fatalf("unknown plan should explain available ids, got: %s", blocksText(res.Content))
	}
}

func TestArsenalToolInRoleLists(t *testing.T) {
	ts := NewToolSet(nil, "")
	planner := ts.PlannerTools()
	worker := ts.WorkerTools()
	foundP, foundW := false, false
	for _, tool := range planner {
		if tool.Name() == "arsenal_search" {
			foundP = true
		}
	}
	for _, tool := range worker {
		if tool.Name() == "arsenal_search" {
			foundW = true
		}
	}
	if !foundP || !foundW {
		t.Fatalf("arsenal_search must be in planner(%v) and worker(%v) tools", foundP, foundW)
	}
}

func truncateForLog(s string) string {
	if len(s) > 400 {
		return s[:400] + "..."
	}
	return s
}

// callRunbook 调用 arsenal_runbook。
func callRunbook(t *testing.T, input string) string {
	t.Helper()
	ts := NewToolSet(nil, "")
	res, err := ts.arsenalRunbook().Call(context.Background(), json.RawMessage(input), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	return blocksText(res.Content)
}

func TestArsenalRunbookRendersCommands(t *testing.T) {
	out := callRunbook(t, "{\"plan\":\"web-to-rce\",\"target\":\"10.0.0.5\",\"vars\":{\"url\":\"https://t.example\"}}")
	if !strings.Contains(out, "10.0.0.5") {
		t.Fatalf("target 未进入命令模板：%s", truncateForLog(out))
	}
	if strings.Contains(out, "{{target}}") || strings.Contains(out, "{{url}}") {
		t.Fatalf("已提供的变量不应保留占位符：%s", truncateForLog(out))
	}
	if !strings.Contains(out, "\"missing\"") {
		t.Fatalf("应给出缺值清单：%s", truncateForLog(out))
	}
}

func TestArsenalRunbookPreservesCapabilityMetadata(t *testing.T) {
	out := callRunbook(t, "{\"plan\":\"web-to-rce\",\"target\":\"10.0.0.5\",\"vars\":{\"url\":\"https://t.example\"}}")
	for _, want := range []string{
		`"covers":["HTTP service liveness probing"`,
		`"requires":["candidate hosts or URLs"`,
		`"observables":["HTTP requests to probed paths"`,
		`"falsifiers":["connections time out across all candidates"`,
		`"covers":["TCP tunneling over HTTP or WebSocket"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("arsenal_runbook output lost %s: %s", want, truncateForLog(out))
		}
	}
}

func TestArsenalRunbookUnknownPlan(t *testing.T) {
	out := callRunbook(t, "{\"plan\":\"nope\"}")
	if !strings.Contains(out, "没有能力链") {
		t.Fatalf("未知能力链应说明可用项：%s", truncateForLog(out))
	}
}

func TestArsenalRunbookInRoleLists(t *testing.T) {
	ts := NewToolSet(nil, "")
	for name, list := range map[string][]actool.CoreTool{"planner": ts.PlannerTools(), "worker": ts.WorkerTools()} {
		found := false
		for _, tool := range list {
			if tool.Name() == "arsenal_runbook" {
				found = true
			}
		}
		if !found {
			t.Fatalf("arsenal_runbook 必须在 %s 工具集里", name)
		}
	}
}
