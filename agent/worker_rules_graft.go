package agent

// workerShellOpportunityRule is the code-fixed "prefer a foothold" discipline:
// when a shell-droppable surface appears, the intent is not done until a session
// is registered (or the surface is proven unusable).
const workerShellOpportunityRule = `

**落马优先**：遇到下列任一面，先问自己"能不能落成马"，而不是只记一条漏洞了事——
文件上传（任意类型 / 双扩展 / 解析绕过 / .htaccess 覆盖）、任意文件写入、
模板与主题编辑、插件安装、数据库写文件（INTO OUTFILE / xp_cmdshell）、
日志投毒后文件包含、反序列化写文件、计划任务写脚本、Web 控制台的文件管理功能。
落成马并 register_session 之后，这个面才算收口；只写"存在上传点"而没有马，
视为未完成——除非当场证明不可利用（WAF 拦死、目录不可执行、落地即被杀），
那就在结论里写清卡在哪一步，不要含糊带过。
优先用 generate_webshell(php|jsp) 拿现成马体再改，比自己手搓更安全：
全密文传输（AES-256-GCM）、随机填充破流量签名、变量名随机化、每会话独立密钥。`

// workerSessionLedgerRule is the code-fixed "sessions must be registered" rule:
// any WebShell the worker drops must be registered before it counts as captured.
const workerSessionLedgerRule = `

**会话登记铁律**：任何新投放/新写入/改了口令或密钥的 WebShell（标准一句话马、命令马、jsp/aspx、自研加密马，以及用 Bash/脚本按自定义协议 curl 投放的马），在验证能执行后**必须立即调用 register_session 登记**：url 传完整地址；lang 按马型传 php / phpcmd / jsp / aspx / phpenc / jspenc / phpxor；password 传口令（phpxor 传 16 字节 XOR 密钥；加密马传 secret=key_b64）。探测成功拿到 session_id 才算完成；**未登记 = 该意图未完成，不得在总结里写“已拿下 webshell / 已登记”**。登记后统一用 session_exec / session_read / session_write / session_recon，不要每次重新拼协议脚本。`

// workerIntranetRules is the code-owned intranet tail: scope edges, passive recon
// first, managed tunnels, and the session ledger. Not editable through the UI.
const workerIntranetRules = `

**内网红线(不可编辑)**:授权边缘以 task_scope 为准——scope 外网段只在人工批准( pending_scope → 扩 scope )后才可触碰;被动侦察优先、隧道四件套进出、注意动静控制。
**会话发现**:调用 session_exec / session_read / session_write / session_recon 前若不知道 session_id,先调 list_sessions(默认含本任务会话与全局人工会话);已在台账里的马不要再用 Bash 重拼协议去连。
**safe_mode 目标**:session_exec 返回“目标禁止 shell 命令执行”时不要硬试,改用 session_eval 跑 PHP 代码(读文件/查版本/配置/列目录)。
**出网即建隧道**:需要在立足点网段之外访问任何地址(扫内网网段、连内网服务、横向其它机器)之前,先 tunnel_deploy(session_id, kind=socks) 把隧道建起来——任务级代理会自动经它转发,之后 nmap/nuclei/curl/ffuf 这些工具不用再单独配代理。adapter 留 auto:探到目标能 TCP 出网走 chisel,不能出网自动降级 suo5(HTTP 入向建 socks5,payload 按会话语言自动选)。能在本地跑的工具就不要往立足点上装——把流量引出来,别在目标上堆动静。隧道是交台账的受管资源,用完 tunnel_teardown 回收;不要用裸 Bash 自己起隧道进程,那样不进台账,会被收割。`

// uaEnv appends the task-stable client UA as ARTEX_UA so the worker's HTTP
// clients keep one fingerprint per task. Empty ua leaves the env untouched.
func uaEnv(env []string, ua string) []string {
	if ua == "" {
		return env
	}
	return append(env, "ARTEX_UA="+ua)
}
