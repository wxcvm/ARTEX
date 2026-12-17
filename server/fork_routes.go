package server

// registerForkRoutes mounts the intranet, WebShell, C2, armor, proxy-pool and
// other fork-only APIs that share the upstream permission model. The handlers
// live in their feature files; keeping their routes in one table makes it
// obvious which URLs exist and prevents a merge from silently dropping a page's
// backing endpoints (for example GET /api/webshell returning 404).
func (s *Server) registerForkRoutes(mux *apiMux) {
	// 内网作战：立足点会话、文件操作、移交、隧道、凭据与拓扑。
	s.handleAuth(mux, "GET /api/sessions", s.intranetListSessions)
	s.handleAuth(mux, "GET /api/sessions/{id}", s.intranetGetSession)
	s.handleAuth(mux, "POST /api/sessions/{id}/exec", s.intranetExec)
	s.handleAuth(mux, "POST /api/sessions/{id}/eval", s.intranetEval)
	s.handleAuth(mux, "POST /api/sessions/{id}/fileop", s.intranetFileOp)
	s.handleAuth(mux, "POST /api/sessions/{id}/probe", s.intranetProbeSession)
	s.handleAuth(mux, "POST /api/sessions/{id}/list", s.intranetListDir)
	s.handleAuth(mux, "POST /api/sessions/{id}/read", s.intranetReadFile)
	s.handleAuth(mux, "POST /api/sessions/{id}/write", s.intranetWriteFile)
	s.handleAuth(mux, "GET /api/sessions/{id}/download", s.intranetDownloadFile)
	s.handleAuth(mux, "DELETE /api/sessions/{id}", s.intranetDeleteSession)
	s.handleAuth(mux, "POST /api/sessions/{id}/handoff", s.sessionHandoff)
	s.handleAuth(mux, "GET /api/tunnels", s.intranetListTunnels)
	s.handleAuth(mux, "POST /api/tunnels/{id}/teardown", s.intranetTeardownTunnel)
	s.handleAuth(mux, "GET /api/credentials", s.intranetListCredentials)
	s.handleAuth(mux, "GET /api/intranet/topology", s.intranetTopology)

	// WebShell 管理（人工登记的 HTTP 马；执行与文件沿用 /api/sessions/{id}/*）。
	s.handleAuth(mux, "GET /api/webshell", s.webshellList)
	s.handleAuth(mux, "POST /api/webshell", s.webshellCreate)
	s.handleAuth(mux, "PATCH /api/webshell/{id}", s.webshellUpdate)
	s.handleAuth(mux, "DELETE /api/webshell/{id}", s.webshellDelete)
	s.handleAuth(mux, "POST /api/webshell/{id}/test", s.webshellTest)
	s.handleAuth(mux, "POST /api/webshell/{id}/chat", s.webshellChat)
	s.handleAuth(mux, "GET /api/webshell/{id}/history", s.webshellHistory)
	s.handleAuth(mux, "DELETE /api/webshell/{id}/history", s.webshellClearHistory)
	s.handleAuth(mux, "POST /api/webshell/{id}/register-asset", s.webshellRegisterAsset)

	// 内置 C2：监听器、会话、任务、事件、文件与 AI 会话绑定。
	s.handleAuth(mux, "GET /api/c2/listeners", s.c2ListListeners)
	s.handleAuth(mux, "POST /api/c2/listeners", s.c2CreateListener)
	s.handleAuth(mux, "POST /api/c2/listeners/{id}/start", s.c2StartListener)
	s.handleAuth(mux, "POST /api/c2/listeners/{id}/stop", s.c2StopListener)
	s.handleAuth(mux, "DELETE /api/c2/listeners/{id}", s.c2DeleteListener)
	s.handleAuth(mux, "GET /api/c2/listeners/{id}/payload", s.c2ListenerPayload)
	s.handleAuth(mux, "GET /api/c2/sessions", s.c2ListSessions)
	s.handleAuth(mux, "DELETE /api/c2/sessions/{id}", s.c2DeleteSession)
	s.handleAuth(mux, "POST /api/c2/sessions/{id}/tasks", s.c2CreateTask)
	s.handleAuth(mux, "POST /api/c2/sessions/{id}/chat", s.c2Chat)
	s.handleAuth(mux, "GET /api/c2/sessions/{id}/files", s.c2ListFiles)
	s.handleAuth(mux, "GET /api/c2/tasks", s.c2ListTasks)
	s.handleAuth(mux, "POST /api/c2/tasks/{id}/cancel", s.c2CancelTask)
	s.handleAuth(mux, "GET /api/c2/events", s.c2ListEvents)

	// 受管文件投递（下载入口 /s/{token}/{name} 在 root mux，见 handlerFor）。
	s.handleAuth(mux, "POST /api/stage", s.stageCreate)
	s.handleAuth(mux, "GET /api/stage", s.stageList)
	s.handleAuth(mux, "DELETE /api/stage/{token}", s.stageDelete)

	// 反审查/破甲模式。
	s.handleAuth(mux, "GET /api/armor/status", s.armorStatus)
	s.handleAuth(mux, "GET /api/armor/refusal-samples", s.armorRefusalSamples)
	s.handleAuth(mux, "POST /api/armor/ai-rewrite", s.armorAIRewrite)
	s.handleAuth(mux, "POST /api/armor/ai-propose-rules", s.armorAIProposeRules)
	s.handleAuth(mux, "GET /api/armor/fallback", s.armorFallbackGet)
	s.handleAuth(mux, "POST /api/armor/fallback", s.armorFallbackSet)
	s.handleAuth(mux, "GET /api/armor/rules", s.armorRulesList)
	s.handleAuth(mux, "POST /api/armor/rules", s.armorRuleUpsert)
	s.handleAuth(mux, "POST /api/armor/rules/toggle", s.armorRuleToggle)
	s.handleAuth(mux, "DELETE /api/armor/rules", s.armorRuleDelete)
	s.handleAuth(mux, "POST /api/armor/normalize", s.armorNormalizePreview)
	s.handleAuth(mux, "GET /api/armor/presets", s.armorPresetsList)
	s.handleAuth(mux, "GET /api/armor/presets/{id}", s.armorPresetGet)
	s.handleAuth(mux, "PUT /api/armor/presets/{id}", s.armorPresetUpdate)
	s.handleAuth(mux, "POST /api/armor/presets", s.armorPresetSave)
	s.handleAuth(mux, "DELETE /api/armor/presets/{id}", s.armorPresetDelete)
	s.handleAuth(mux, "POST /api/armor/presets/{id}/apply", s.armorPresetApply)

	// 出口代理与 IP 代理池控制面（候选 CRUD 已在 apiRoutes 中注册）。
	// Upstream owns /api/proxy-pool* for candidate entries. The fork dynamic
	// egress pool (subscription/gateway/static, mihomo lifecycle) lives under
	// its own /api/ip-proxy-pool/* namespace.
	s.handleAuth(mux, "GET /api/ip-proxy-pool/state", s.proxyPoolState)
	// One-click auto-allow for ask approvals (deny rules stay enforced).
	s.handleAuth(mux, "GET /api/guard/auto-allow", s.guardAutoAllow)
	s.handleAuth(mux, "PUT /api/guard/auto-allow", s.guardAutoAllow)
	s.handleAuth(mux, "GET /api/egress/proxies", s.egressList)
	s.handleAuth(mux, "POST /api/egress/proxies", s.egressCreate)
	s.handleAuth(mux, "PUT /api/egress/proxies/{id}", s.egressUpdate)
	s.handleAuth(mux, "DELETE /api/egress/proxies/{id}", s.egressDelete)
	s.handleAuth(mux, "POST /api/egress/proxies/{id}/activate", s.egressActivate)
	s.handleAuth(mux, "POST /api/settings/proxy/test", s.testEgressProxy)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/fetch", s.proxyPoolFetch)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/enable", s.proxyPoolEnable)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/disable", s.proxyPoolDisable)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/switch", s.proxyPoolSwitch)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/test", s.proxyPoolTest)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/autoswitch", s.proxyPoolSetAutoSwitch)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/rotate", s.proxyPoolRotateNow)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/gateway", s.proxyPoolSetGateway)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/gateway/refresh", s.proxyPoolRefreshGateway)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/gateway/rotate-sid", s.proxyPoolRotateSID)
	s.handleAuth(mux, "POST /api/ip-proxy-pool/static", s.proxyPoolSetStatic)

	// VPS 台账与 SSH 探活。
	s.handleAuth(mux, "GET /api/vps", s.pgListVPS)
	s.handleAuth(mux, "POST /api/vps", s.pgCreateVPS)
	s.handleAuth(mux, "PATCH /api/vps/{id}", s.pgUpdateVPS)
	s.handleAuth(mux, "DELETE /api/vps/{id}", s.pgDeleteVPS)
	s.handleAuth(mux, "POST /api/vps/{id}/check", s.pgCheckVPS)

	// 知识库浏览、导入导出与人工入库候选。
	s.handleAuth(mux, "GET /api/kb/status", s.kbStatus)
	s.handleAuth(mux, "GET /api/kb/search", s.kbSearch)
	s.handleAuth(mux, "GET /api/kb/entry", s.kbEntry)
	s.handleAuth(mux, "POST /api/kb/entry", s.kbCreateEntry)
	s.handleAuth(mux, "GET /api/kb/export", s.kbExport)
	s.handleAuth(mux, "POST /api/kb/import", s.kbImport)
	s.handleAuth(mux, "GET /api/tasks/{id}/kb-candidates", s.kbTaskCandidates)

	// CVE 语料同步与自动同步开关。
	s.handleAuth(mux, "GET /api/cve/status", s.cveStatus)
	s.handleAuth(mux, "GET /api/cve/search", s.cveSearchUI)
	s.handleAuth(mux, "POST /api/cve/match", s.cveMatch)
	s.handleAuth(mux, "POST /api/cve/sync", s.cveSync)
	s.handleAuth(mux, "POST /api/cve/sync/stop", s.cveSyncStop)
	s.handleAuth(mux, "GET /api/cve/sync", s.cveSyncStatus)
	s.handleAuth(mux, "GET /api/cve/autosync", s.cveAutoSyncGet)
	s.handleAuth(mux, "POST /api/cve/autosync", s.cveAutoSyncSet)

	// 垃圾清理、待授权网段与若干运维/编辑接口。
	s.handleAuth(mux, "GET /api/maintenance/cleanup", s.getCleanup)
	s.handleAuth(mux, "POST /api/maintenance/cleanup", s.postCleanup)
	s.handleAuth(mux, "GET /api/tasks/{id}/pending-scope", s.pendingScopeList)
	s.handleAuth(mux, "POST /api/pending-scope/{id}/decide", s.pendingScopeDecide)
	s.handleAuth(mux, "GET /api/tasks/{id}/experts", s.pgTaskExperts)
	s.handleAuth(mux, "POST /api/tasks/{id}/chat/rewind", s.taskChatRewind)
	s.handleAuth(mux, "POST /api/conversations/{id}/rewind", s.pgRewindConversation)
	s.handleAuth(mux, "GET /api/settings/update-network", s.getUpdateSettings)
	s.handleAuth(mux, "PUT /api/settings/update-network", s.putUpdateSettings)
	s.handleAuth(mux, "GET /api/sidebar-status", s.sidebarStatusHandler)
	s.handleAuth(mux, "GET /api/mcp/presets", s.mcpPresetsHandler)
	s.handleAuth(mux, "GET /api/system/resources", s.systemResourcesHandler)
	s.handleAuth(mux, "GET /api/system/readiness", s.systemReadiness)
	s.handleAuth(mux, "GET /api/tools/nuclei-templates", s.nucleiTemplateStatsHandler)
	s.handleAuth(mux, "DELETE /api/logs", s.clearLogs)
	s.handleAuth(mux, "DELETE /api/intercept/history", s.interceptClearHistory)
	s.handleAuth(mux, "PUT /api/skills/{name}/category", s.setSkillCategory)
	s.handleAuth(mux, "GET /api/skills/search", s.searchSkillDocs)
	s.handleAuth(mux, "POST /api/skills/reindex", s.reindexSkillDocs)
}
