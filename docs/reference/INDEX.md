# ARTEX 外部项目/分支深度索引

快照日期：2026-12-11 ｜ 生成时间：2026-12-11T12:25:41+0800

本索引把外部自主渗透项目、ARTEX 衍生 Fork 与分支放在同一张可核查的表中。每个条目固定 `repo@commit`，代码证据以 `path#Lx-Ly` 记录；深档在 `projects/` 下，分支清单在 `branches/` 下。

- 横向分析：[LANDSCAPE.md](LANDSCAPE.md)
- 方法与字段：[METHOD.md](METHOD.md) / [SCHEMA.md](SCHEMA.md)

## 统计

- 项目：**80**（Tier S 14 / Tier A 24 / Tier B 42）
- 分支：**2698**
- 深档：**38** 个 Markdown 文件

## 状态口径

- `code_verified`：读过源码，证据可回读；`doc_claimed`：仅有 README/文档声明；`unverified`：尚未核验。
- `design_ref`：只作为设计参考；`adapter`：可做适配层；`port_candidate`：值得独立移植评估；`ignore`：不采用；`security_reject`：有安全/许可阻断。
- Tier S/A 项目要求深档；Tier B 先做目录级覆盖，深档按优先级排队。

## Tier S

| 项目 | 家族 | 主要扩展名（文件数） | 分支 | 许可证 | 固定 SHA | 深档 |
|---|---|---|---:|---|---|---|
| Decepticon | agent-harness, red-team | — | 104 | Apache-2.0 | `f5321cc2c64e` | [decepticon](projects/decepticon.md) |
| ARTEX 0.4.8-v2 Linux | artex-family, local-snapshot | (none) | 0 | NOASSERTION | `local:c49582` | [artex-0.4.8](projects/artex-0.4.8.md) |
| ARTEX-God | artex-family, intranet | .go | 1 | AGPL-3.0 | `f17b92588206` | [artex-god](projects/artex-god.md) |
| ARTEX-Pro | artex-family | .go | 19 | AGPL-3.0 | `1bc088e1a0ed` | [wpsec-artex-pro](projects/wpsec-artex-pro.md) |
| AntiFox | artex-family, evidence-reporting | .go | 1 | AGPL-3.0 | `deef065c4bff` | [antifox](projects/antifox.md) |
| FORANG | artex-family, c2 | .go | 1 | AGPL-3.0 | `aa2bfa02f184` | [forang](projects/forang.md) |
| HuaTex 0.4.1 | artex-family, local-snapshot | .zst | 0 | AGPL-3.0 | `local:b928dc` | [huatex-0.4.1](projects/huatex-0.4.1.md) |
| Pojun | artex-family, c2 | .go | 35 | AGPL-3.0 | `4add13058ee8` | [pojun](projects/pojun.md) |
| RuoJi6/ARTEX | artex-family, upstream-continuation | .go | 24 | AGPL-3.0 | `c55619579183` | [ruoji6-artex](projects/ruoji6-artex.md) |
| ScopeWeaver | artex-family, localization | .go | 61 | AGPL-3.0 | `a4815b69f5cc` | [scopeweaver](projects/scopeweaver.md) |
| artex-ymh | artex-family | .go | 1 | AGPL-3.0 | `48adc7f1d8f6` | [artex-ymh](projects/artex-ymh.md) |
| ycode | artex-family, intranet | .go | 1 | AGPL-3.0 | `ffef5e28d9c1` | [ycode](projects/ycode.md) |
| PentAGI | network-kill-chain, multi-agent | .go | 3 | MIT | `bfe9bf15a574` | [pentagi](projects/pentagi.md) |
| Parrier | web-api, mobile, red-team | .go | 6 | PolyForm-NC | `2f6edecca637` | [parrier](projects/parrier.md) |

## Tier A

| 项目 | 家族 | 主要扩展名（文件数） | 分支 | 许可证 | 固定 SHA | 深档 |
|---|---|---|---:|---|---|---|
| CyberStrikeAI | agent-platform | — | 0 | NOASSERTION | `—` | [cyberstrikeai](projects/cyberstrikeai.md) |
| sapper-v2 | competition, multi-agent | .json | 1 | MIT | `d6641ea5720e` | [sapper-v2](projects/sapper-v2.md) |
| Agent Zero | general-agent, web-ui | .py | 6 | MIT | `a6e41ca5330a` | [agentzero](projects/agentzero.md) |
| Cairn | harness, graph | .py | 4 | AGPL-3.0 | `8e7e0ea67552` | [cairn](projects/cairn.md) |
| CyberStrike | harness, security-knowledge | .ts | 13 | AGPL-3.0 | `5242515f7b1f` | [cyberstrike](projects/cyberstrike.md) |
| Cybermes | harness, skills | .md | 20 | Apache-2.0 | `657b5b27947c` | [cybermes](projects/cybermes.md) |
| RAPTOR | harness, code-audit | .py | 7 | MIT | `31669dbac50e` | [raptor](projects/raptor.md) |
| cyber-harness | harness | .go | 14 | AGPL-3.0 | `9b0d42a64c66` | [cyber-harness](projects/cyber-harness.md) |
| HexStrike AI | mcp, tool-bridge | .png | 1 | MIT | `d689933ff579` | [hexstrike](projects/hexstrike.md) |
| DarkMoon | multi-agent, cloud-ad-k8s | .py | 23 | AGPL-3.0 | `69b83b2a05b7` | [darkmoon](projects/darkmoon.md) |
| AIRecon | network-kill-chain, kali | .py | 4 | MIT | `e5bb22b5089f` | [airecon](projects/airecon.md) |
| LuaN1aoAgent | network-kill-chain, autonomous | .ts | 4 | AGPL-3.0 | `78c1d38948c7` | [luan1ao](projects/luan1ao.md) |
| Pentest-Swarm-AI | network-kill-chain, multi-agent | .go | 14 | AGPL-3.0 | `348852b27f8f` | [pentest-swarm](projects/pentest-swarm.md) |
| RedAmon | network-kill-chain, attack-surface | .ts | 8 | MIT | `a9476576fb2d` | [redamon](projects/redamon.md) |
| redcell | network-kill-chain, langgraph | .py | 34 | MIT | `8f5bc49eab32` | [redcell](projects/redcell.md) |
| hackingBuddyGPT | research, autonomous | .py | 3 | MIT | `e23d91859255` | [hackingbuddy](projects/hackingbuddy.md) |
| Apex | web-api, autonomous | .ts | 500 | Apache-2.0 | `872f584ce5d0` | [apex](projects/apex.md) |
| PentestGPT | web-api, research | .py | 24 | MIT | `e8b1bb77d1ac` | [pentestgpt](projects/pentestgpt.md) |
| PentesterFlow | web-api, terminal | .ts | 4 | Apache-2.0 | `98882325026e` | [pentesterflow](projects/pentesterflow.md) |
| Shannon | web-api, sast | .ts | 3 | AGPL-3.0 | `ccd96a286f63` | [shannon](projects/shannon.md) |
| Strix | web-api, multi-agent | .py | 348 | Apache-2.0 | `a760d50dcefd` | [strix](projects/strix.md) |
| T3MP3ST | web-api, multi-agent | .json | 2 | AGPL-3.0 | `29824d5625ed` | [t3mp3st](projects/t3mp3st.md) |
| Xalgorix | web-api, network-kill-chain | .go | 500 | Apache-2.0 | `b6ac72baa39e` | [xalgorix](projects/xalgorix.md) |
| deadend-cli | web-api, autonomous | .log | 8 | AGPL-3.0 | `34e8371739d7` | [deadend](projects/deadend.md) |

## Tier B

| 项目 | 家族 | 主要扩展名（文件数） | 分支 | 许可证 | 固定 SHA | 深档 |
|---|---|---|---:|---|---|---|
| cochise | ad, research | .json | 2 | MIT | `4db4fded8943` | `cochise`（待补） |
| seclab-taskflow-agent | agent-framework, codeql | .py | 70 | MIT | `d29f1904bb82` | `seclab-taskflow`（待补） |
| AIPEN-ARTEX | artex-family | .go | 1 | AGPL-3.0 | `e6ec56999175` | `winezer0-aipen-artex`（待补） |
| ARTEX-English | artex-family, localization | .go | 54 | AGPL-3.0 | `8836884c74b0` | `skilfoy-artex-english`（待补） |
| ARTEX-Trace | artex-family | .go | 1 | AGPL-3.0 | `4324827e66da` | `galact-artex-trace`（待补） |
| ARTEX-main | artex-family | .go | 4 | AGPL-3.0 | `cf084b8fc7be` | `sharenjun-artex-main`（待补） |
| artex-global | artex-family, localization | .go | 2 | AGPL-3.0 | `06b36d721924` | `jiwoochris-artex-global`（待补） |
| artex-ko-plus | artex-family, localization | .go | 1 | AGPL-3.0 | `556495c52ce7` | `bdg9412-artex-ko-plus`（待补） |
| artex-zh | artex-family, localization | .go | 1 | AGPL-3.0 | `bf2680abcecb` | `afogsheep-artex-zh`（待补） |
| ijlalhaider313/ARTEX | artex-family, secrets | .md | 1 | AGPL-3.0 | `cc96dd31bb07` | `ijlalhaider-artex`（待补） |
| proofline | artex-family, verification | .go | 171 | AGPL-3.0 | `9e3d655176c7` | `nemo-crypto-proofline`（待补） |
| scopeweaver (elementalsouls) | artex-family, localization | .go | 1 | AGPL-3.0 | `a89795a98f98` | `elementalsouls-scopeweaver`（待补） |
| AI-OPS | assistant, open-llm | .py | 3 | MIT | `86c9e62d8c1f` | `ai-ops`（待补） |
| EVA | assistant, multi-backend | .py | 1 | MIT | `57ab2234d4c1` | `eva`（待补） |
| AutoPentestX | automation, reporting | .py | 1 | MIT | `c324bc5b8aa6` | `autopentestx`（待补） |
| BoxPwnr | benchmark, ctf | .py | 64 | AGPL-3.0 | `6e2778ce6741` | `boxpwnr`（待补） |
| pentest-copilot | browser-extension | .ts | 25 | MIT | `cd512edd037a` | `pentest-copilot`（待补） |
| Echidna | c2, mythic | .vue | 2 | NOASSERTION | `711128bdcfa0` | `echidna`（待补） |
| Sage | c2, mythic | .py | 5 | AGPL-3.0 | `cbff42f0abc5` | `sage`（待补） |
| virga | c2, implant | .go | 3 | MIT | `ee38989f1fc5` | `virga`（待补） |
| pentest-ai-agents | claude-subagents | .md | 2 | MIT | `e5d7aa02c4c0` | `pentest-ai-agents`（待补） |
| guardian-cli | cli, gemini | .py | 3 | MIT | `51864a81f484` | `guardian-cli`（待补） |
| pentest-ai | cli, mcp | .py | 30 | MIT | `fd091a997f99` | `pentest-ai`（待补） |
| cain-agent | cloud, deterministic-pipeline | .md | 57 | Apache-2.0 | `2e3f4f1c0c63` | `cain-agent`（待补） |
| ctf-agent | ctf | .py | 1 | MIT | `3366d569557c` | `ctf-agent`（待补） |
| tinyctfer | ctf, intent-runtime | .py | 1 | NOASSERTION | `11881fae68ef` | `tinyctfer`（待补） |
| AutoRedTeam-Orchestrator | mcp, audit | .py | 2 | MIT | `3723930d7da3` | `autoreteam`（待补） |
| BreachWeave | multi-agent, competition | .md | 3 | Apache-2.0 | `bc2d9502a262` | `breachweave`（待补） |
| Zen-Ai-Pentest | multi-agent, compliance | (none) | 61 | MIT | `a32344d8e4c0` | `zen-ai`（待补） |
| Nebula | recon, assistant | .py | 171 | BSD | `0bce113b7de5` | `nebula`（待补） |
| ARTEMIS | research, codex | .rs | 6 | Apache-2.0 | `f309242d2a74` | `artemis`（待补） |
| AutoPentest-DRL | research, reinforcement-learning | .py | 1 | BSD | `e73507efa984` | `autopentest-drl`（待补） |
| Cyber-Zero | research, training | (none) | 36 | NOASSERTION | `e0c4493ac27d` | `cyber-zero`（待补） |
| HackSynth | research, planner-summarizer | .json | 1 | AGPL-3.0 | `48a41f795dda` | `hacksynth`（待补） |
| Incalmo | research, c2 | .py | 23 | MIT | `8cd02e0e9488` | `incalmo`（待补） |
| VulnBot | research, multi-agent | .py | 1 | MIT | `9a12effa43e2` | `vulnbot`（待补） |
| mapta | research, multi-agent | .json | 1 | MIT | `0c167b86aede` | `mapta`（待补） |
| NeuroSploit | rust, agent | .md | 76 | MIT | `cb0bf42d02d4` | `neurosploit`（待补） |
| AI-VAPT | vapt | .tsx | 1 | NOASSERTION | `36b603f8cc67` | `ai-vapt`（待补） |
| redai | verification, workbench | .ts | 2 | MIT | `3ba2a98fb70e` | `redai`（待补） |
| PentestCode | web-api, opencode-fork | .ts | 2 | MIT | `6565a0cd60e3` | `pentestcode`（待补） |
| BugTraceAI | web-suite, self-hosted | .md | 2 | Apache-2.0 | `016697fb84b0` | `bugtraceai`（待补） |

## 未取回或排除

| id | 状态 | 原因 |
|---|---|---|
| `cyberstrikeai` | unavailable | remote: Repository not found.
fatal: repository 'https://github.com/AIPentest/CyberStrikeAI/' not found |

