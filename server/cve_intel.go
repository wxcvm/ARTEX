package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	kb "github.com/Autumn-27/artex/kbclient"
)

// cveIntelSnapshot returns the source rows and freshness summary for the CVE
// status endpoint. A nil or legacy client yields an empty, valid summary.
func cveIntelSnapshot(c *kb.CVEClient) ([]kb.IntelFeedStatus, kb.IntelSourceSummary) {
	feeds := []kb.IntelFeedStatus{}
	if c != nil {
		if rows, err := c.IntelStatus(); err == nil && rows != nil {
			feeds = rows
		}
	}
	return feeds, kb.SummarizeIntelStatus(feeds, time.Now().UTC(), kb.DefaultIntelStaleAfter)
}

// cveMatch is POST /api/cve/match. It uses the same package/ecosystem/version
// query as the cve_match agent tool and is read-only: results are advisory
// applicability states (candidate/unknown/not_affected), never finding
// confirmations, and the handler writes no task or finding state.
func (s *Server) cveMatch(w http.ResponseWriter, r *http.Request) {
	if agent.CVE == nil {
		writeErr(w, 503, "CVE 语料未启用（redteam/cve.db 不存在）")
		return
	}
	if r.Body == nil {
		writeErr(w, 400, "请求体不能为空")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	var req kb.IntelMatchRequest
	if err := dec.Decode(&req); err != nil {
		writeErr(w, 400, "参数解析失败: "+err.Error())
		return
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeErr(w, 400, "参数解析失败: 请求体只能包含一个 JSON 对象")
		return
	}
	req.Package = strings.TrimSpace(req.Package)
	req.Ecosystem = strings.TrimSpace(req.Ecosystem)
	req.Version = strings.TrimSpace(req.Version)
	if req.Package == "" || req.Ecosystem == "" {
		writeErr(w, 400, "package 和 ecosystem 不能为空")
		return
	}
	matches, err := agent.CVE.MatchIntel(req)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if matches == nil {
		matches = []kb.IntelMatchResult{}
	}
	writeJSON(w, 200, map[string]any{
		"package":   req.Package,
		"ecosystem": req.Ecosystem,
		"version":   req.Version,
		"count":     len(matches),
		"matches":   matches,
		"read_only": true,
		"note":      "candidate/unknown/not_affected only; local feeds never confirm a finding or prove exploitability",
	})
}
