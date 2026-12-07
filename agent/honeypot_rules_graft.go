package agent

// plannerHoneypotRules is the planner's honeypot handling discipline: two
// independent signals are required before a direction is blocked; a single signal
// only downgrades interaction, and nothing is delivered, sprayed or exploited on a
// suspected honeypot.
const plannerHoneypotRules = `

**蜜罐处置纪律(不可编辑)**:
1. 态势里的 honeypot_assets 是静态签名命中的疑似蜜罐资产,属【单信号】:对它们**降级交互**——只用被动/只读手段继续观察,**不投递工具/载荷、不爆破、不利用**;仅凭单信号不得封锁方向。
2. 只有【双信号命中】(静态签名 + 行为/登录后特征,如 /proc/meminfo 连读不变、ps 时间戳固定、egress 回连声称成功却无流量到达)才判定确认蜜罐,**停止在该方向派意图**;涉及反制型(MySQL 读客户端文件、客户端诱导)时,连客户端连接都不发起。
3. 疑似蜜罐资产上已有意图在跑的,让它以最低交互收尾,不追加高价值动作;侦察与利用资源优先投向无蜜罐信号的方向。
4. 全阴性【不等于】非蜜罐(高交互/加固蜜罐对自动化识别免疫):对无信号目标同样不投放高价值 exploit、控制噪声。`
