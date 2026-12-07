package db

import "fmt"

// Built-in platform-baseline intercept rule sets migrated from the private
// fork. Every set is seeded once (gated by its own settings key), action=ask and
// builtin=true so the UI refuses to delete or disable them; an operator can still
// approve a single call.

// stageShareHint nudges the agent toward the managed file-delivery tool.
const stageShareHint = "临时 HTTP 服务易遗忘暴露(无 TTL、任务结束即成孤儿、目录里常混有战利品与凭据)。请改用 stage_share 工具投递文件(受管暂存:随机 token 路径、硬 TTL 到期自动销毁、可一次性即焚)。"

type builtinRule struct {
	name    string
	pattern string
}

// builtinHTTPServerRules blocks ad-hoc HTTP servers used to deliver payloads.
var builtinHTTPServerRules = []builtinRule{
	{
		name:    "[内置] 临时 HTTP 服务: python -m http.server",
		pattern: `(?i)\bpython[0-9.]*\s+-m\s+(?:http\.server|SimpleHTTPServer)\b`,
	},
	{
		name:    "[内置] 临时 HTTP 服务: php -S",
		pattern: `(?i)\bphp[0-9.]*\s+-S\b`,
	},
	{
		name:    "[内置] 临时 HTTP 服务: busybox httpd",
		pattern: `(?i)\bbusybox\s+httpd\b`,
	},
	{
		name:    "[内置] 临时 HTTP 服务: ruby -run -e httpd",
		pattern: `(?i)\bruby\b[^\n|;]{0,60}-e\s+httpd\b`,
	},
	{
		name:    "[内置] 临时 HTTP 服务: npx serve / http-server",
		pattern: `(?i)\bnpx\s+(?:-y\s+|--yes\s+)?(?:serve|http-server)\b`,
	},
}

// lateralHint explains why spraying / lateral tools need a human decision.
const lateralHint = "横向移动/口令喷洒属高动静动作(可锁死账号、触发告警),需人工确认,且须确认目标在 RoE 范围内(新网段≠已授权,先登记 task scope)。"

// builtinLateralRules gates spraying and lateral-execution binaries.
var builtinLateralRules = []builtinRule{
	{
		name:    "[内置] 口令喷洒/爆破: crackmapexec/nxc",
		pattern: `(?i)\b(?:crackmapexec|cme|nxc|netexec)\b`,
	},
	{
		name:    "[内置] 口令喷洒/爆破: hydra",
		pattern: `(?i)\bhydra\b`,
	},
	{
		name:    "[内置] 口令喷洒/爆破: medusa",
		pattern: `(?i)\bmedusa\b`,
	},
	{
		name:    "[内置] 横向执行: psexec/wmiexec/smbexec",
		pattern: `(?i)\b(?:psexec|wmiexec|smbexec|atexec|dcomexec)(?:\.py)?\b`,
	},
	{
		name:    "[内置] 域 Kerberos 枚举/喷洒: kerbrute",
		pattern: `(?i)\bkerbrute\b`,
	},
}

// builtinTunnelBinaryRules blocks raw tunnel binaries: only tunnel_deploy keeps a
// ledger, health supervision and reclamation.
var builtinTunnelBinaryRules = []builtinRule{
	{
		name: "[内置] 裸用隧道工具(改用 tunnel_deploy): chisel/frp/ligolo/suo5 等",
		// Only command-position matches; mentioning the word in output is fine.
		pattern: `(?i)(?:^|[|;&]\s*|&&\s*|\|\|\s*|sudo\s+)(?:\S*/)?(?:chisel|frpc|frps|ligolo(?:-ng)?|nps|npc|stowaway|iodine|dnscat2?|suo5)\b`,
	},
}

// tunnelBinaryHint is the operator-facing approval prompt for raw tunnel binaries.
const tunnelBinaryHint = "裸用隧道二进制没有台账/健康看护/自动回收,违反受管资源原则。" +
	"建隧道请改用 tunnel_deploy(内建投递/验证/看护),临时文件投递用 stage_share。" +
	"确需裸用的授权场景可人工放行一次。"

// builtinProtocolClientRules blocks hand-rolled protocol clients before the
// installed toolchain has been tried.
var builtinProtocolClientRules = []builtinRule{
	{
		name:    "[内置] 自研协议客户端(先用已装工具): socket+协议特征",
		pattern: `(?is)(import\s+socket|from\s+socket\s+import|socket\.create_connection)[\s\S]{0,600}(smb2?|mysql|postgres|mssql|tds|kerberos|krb5|ldap|ntlm|dcerpc|ncacn|drsuapi)`,
	},
}

// protocolClientHint is the approval prompt for hand-rolled protocol clients.
const protocolClientHint = "检测到自研协议客户端迹象。工具纪律:协议交互/扫描必须先用已装工具(gogo/naabu/httpx/katana/impacket)与平台工具。" +
	"确认这些工具都无法完成后,人工可放行一次;放行时请在 fact 写明哪个工具不行、为什么。"

// seedBuiltinRuleSet inserts one built-in rule set exactly once.
func (d *DB) seedBuiltinRuleSet(key string, priority int, hint string, rules []builtinRule) error {
	if v, _, _ := d.GetSetting(key); v == "done" {
		return nil
	}
	for _, r := range rules {
		if _, err := d.Exec(`
INSERT INTO intercept_rules(name, enabled, priority, match_target, match_type, pattern, action, message, timeout_enabled, timeout_seconds, timeout_action, builtin)
VALUES ($1, true, $4, 'tool_input', 'regex', $2, 'ask', $3, false, 60, 'deny', true)
ON CONFLICT DO NOTHING`,
			r.name, r.pattern, hint, priority,
		); err != nil {
			return fmt.Errorf("rule %q: %w", r.name, err)
		}
	}
	return d.SetSetting(key, "done")
}

// seedBuiltinIntranetRules installs the migrated private-fork rule sets:
// ad-hoc HTTP delivery, lateral/spray tools, raw tunnel binaries, hand-rolled
// protocol clients.
func (d *DB) seedBuiltinIntranetRules() error {
	sets := []struct {
		key      string
		priority int
		hint     string
		rules    []builtinRule
	}{
		{"intercept_default_rules_v3_http", 85, stageShareHint, builtinHTTPServerRules},
		{"intercept_default_rules_v4", 86, lateralHint, builtinLateralRules},
		{"intercept_default_rules_v5", 87, tunnelBinaryHint, builtinTunnelBinaryRules},
		{"intercept_default_rules_v6", 88, protocolClientHint, builtinProtocolClientRules},
	}
	for _, s := range sets {
		if err := d.seedBuiltinRuleSet(s.key, s.priority, s.hint, s.rules); err != nil {
			return err
		}
	}
	return nil
}
