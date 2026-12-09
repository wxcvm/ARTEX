# 客户端（App/小程序/协议）决策链

> 场景 → 判据/动作。

## APK逆向抽接口与密钥

### 拿到一个 APK,先干什么
- 先做"情报测绘"再动手拆。第一动作是解压 APK(unzip 即可,APK 本质是 zip),扫一遍目录结构:`AndroidManifest.xml` 看包名/权限/组件/exported、`assets/` 和 `res/raw/` 看有没有明文配置,`lib/` 看有没有 native so,`META-INF/` 看签名。判据:这一步 5 分钟内就能判断"是纯 Java/Kotlin 应用"还是"核心逻辑在 native/加固壳里",决定后续走反编译路线还是脱壳/frida 路线。别一上来 jadx 打开就闷头翻代码。
- 这是被混淆(ProGuard/R8/DexGuard)的信号,但混淆 ≠ 加固。先区分:如果 `classes.dex` 能正常反编译出逻辑(只是名字丑),那是普通混淆,接口 URL 和密钥字符串通常还在,直接走字符串搜索;如果 dex 里根本没业务类、只有壳 SDK(如各家加固厂商的 Application 类),那是加固,得先脱壳。判据:全局搜 `http`、`api`、包名关键词,能搜到业务字符串就说明没加壳。

### 混淆 vs 加固 vs 纯净,三岔路怎么选
- 看三个信号量:(1) `classes.dex` 数量与大小——加固壳往往主 dex 极小,真实 dex 藏在 assets 里加密;(2) `AndroidManifest` 的 `application:name` 指向的类是不是加固厂商 SDK(去搜这个类名);(3) `lib/` 下有没有加固特征 so(命名带厂商前缀)。三者任一命中就按加固处理,否则按混淆/纯净处理。判据:这是"决定投多少成本"的分诊,加固要脱壳(重),混淆只需搜索+重命名(轻)。
- 不一定。先问"我要的东西在不在壳外"。接口 URL、H5 页面地址、第三方 SDK 的 appid 这类,常常在 `assets/`、`res/`、`AndroidManifest` 的 `meta-data`、甚至 H5 资源里明文躺着,不脱壳就能拿。只有当核心签名算法、私有密钥在被保护的 dex 里时才值得脱壳。转向:先把"不脱壳能拿的情报"榨干,再决定要不要上脱壳这个重活。

### jadx 打不开或崩了怎么办
- 不是。jadx 崩溃常见原因是 dex 过大、有反反编译的畸形字节码、或多 dex。先降级手段:命令行 `jadx --no-debug-info --show-bad-code` 容错跑;还不行就用 `d2j-dex2jar` 转 jar 再用其他反编译器(procyon/CFR/Fernflower)交叉;再不行就退到 smali 层面,用 `apktool d` 出 smali 直接读汇编。判据:反编译器只是工具,一个不行换一个,smali 永远读得出来。
- 有。不要通读 smali,而是"按线索定位"。先用 grep 在 smali 目录里搜字符串常量(URL、密钥格式、加密算法名如 `AES`/`RSA`/`HmacSHA256`),定位到具体 smali 文件和方法,只精读那几个方法。转向:从"通读代码"转成"字符串驱动的定向阅读",效率高一个数量级。

### 明文密钥/接口的第一波捞取
- 对反编译产物(或直接对 apk 解压目录)做全局字符串搜索,关键词分几类打:协议类 `http://`/`https://`/`ws://`;接口类 `/api/`/`/v1/`/`endpoint`/`base_url`;密钥类 `secret`/`appkey`/`app_secret`/`token`/`ak`/`sk`/`private_key`/`-----BEGIN`;配置类 `password`/`pwd`/`config`。同时扫高熵字符串(长的 base64/hex)。判据:这一波能命中 60% 以上的低垂果实,尤其是第三方云 SDK 的 AK/SK。
- 按"能验证性"排序。云厂商 AK/SK 有固定前缀格式(可识别),推送/统计/地图 SDK 的 key 用途明确,这些优先。对不明字符串,看它在代码里被谁调用——被塞进 HTTP header 或签名函数的才有价值,被当作纯本地缓存 key 的没用。转向:从"我搜到了什么"转成"这个密钥在哪个调用链上、能换来什么",没有下游用途的密钥就是噪音。

### assets/res 里的隐藏配置
- 翻 `assets/` 和 `res/raw/`。很多 App 把配置放这:json/xml/properties 配置文件、内嵌 H5(index.html + js,里面全是接口)、React Native 的 `index.android.bundle`、Flutter 的资源、小程序内核的包。还有 `res/values/strings.xml` 里常有 `base_url`。判据:assets 是"代码之外的第二仓库",逆向新手最容易漏。先把 assets 整个 grep 一遍再说接口是不是动态的。
- 分类处理:JS bundle(RN)可以美化(prettier)后当普通 JS 读,接口都在里面;加密配置则回到代码里找"谁解密了它"——搜文件名字符串,定位读取+解密代码,拿到算法和密钥。转向:遇到加密资源不要硬解,转向"解密方逻辑",密钥一定在客户端手里(白盒),顺着调用链就能挖出来。

### native so 里藏了核心逻辑
- 先别急着 IDA 硬啃 so。分层判断成本:(1) 先看 Java 层调用——native 方法的入参、返回值怎么用,能推出它的"功能语义"(是签名?是加解密?);(2) 用 `frida` hook 这个 native 方法,直接看运行时入参和返回,很多时候黑盒 hook 拿到结果就够了,根本不用读汇编;(3) 只有当需要离线复现算法时才上 IDA/Ghidra 静态分析 so。判据:hook 拿结果 << 逆算法,能黑盒解决就不白盒。
- 先找锚点而不是通读。锚点来源:导出函数名(JNI 方法名 `Java_包名_类_方法`)、字符串引用(算法常量、错误提示)、导入函数(调用了 `AES`/`memcpy`/系统加密 API)。从锚点定位到关键函数后,面对 OLLVM 平坦化,优先用 frida trace/unicorn 模拟执行"跑一遍看数据流",而不是静态硬跟。转向:静态被混淆挡住时,转向动态(frida/模拟执行),用运行时真实数据反推算法。

### 动态下发的接口地址
- 转静态为动态——抓包。真实接口在运行时会全部暴露在网络流量里。搭代理(Burp/mitmproxy)+ 让 App 跑起来,把它点一遍,所有接口自动落网。判据:与其在代码里猜动态逻辑,不如让 App 自己把接口"说"出来。这是从逆向维度转向流量维度。
- 几种可能逐个排:(1) App 用了 SSL Pinning(证书绑定)——最常见,需要绕过(见后条);(2) App 不读系统代理,走了自己的网络栈——需要 VPN 模式抓包(如透明代理/tun)或 frida hook 网络库;(3) App 检测到代理直接拒连——需要隐藏代理特征。转向:抓不到不代表没流量,转向 VPN/tun 层抓包或 hook 网络库这两个正交手段。

### SSL Pinning 挡住了抓包
- 按成本从低到高:(1) 先试通用 frida 脚本(如社区的 universal unpinning 脚本),覆盖 OkHttp/TrustManager/原生等主流实现,大多数 App 一把过;(2) 不行就用 objection 的 `android sslpinning disable`;(3) 还不行说明是自定义 pinning 或在 native 层校验,得手动定位校验函数 hook。判据:先用通用脚本试,90% 的商业 App 能过。
- 换思路,不跟它斗证书:(1) 部分 App 有"测试环境/debug 开关",逆向找有没有关掉 pinning 的配置位;(2) 直接读代码而非抓包——既然目标是"知道有哪些接口",那反编译里的接口定义(Retrofit 注解、URL 常量)本身就是接口清单,不一定非要抓包看流量;(3) 对 flutter 这类,pinning 在 BoringSSL 里,需要 patch so 的特定函数偏移。转向:抓包被 pin 死时,回退到静态读接口定义,或直接 patch/hook native 校验点。

### Retrofit/OkHttp 接口清单的静态提取
- Retrofit 接口都是带注解的 interface。搜注解关键词:`@GET`/`@POST`/`@PUT`/`@DELETE`/`@Path`/`@Query`/`@Body`/`@Headers`,以及 `@Url`。定位到这些 interface 后,每个方法上的路径 + 参数就是一个完整接口签名,配合 base_url 拼出全 URL。判据:Retrofit 的注解让接口清单结构化,比抓包还全(包括没被点到的接口)。
- 运行时反射用到的注解通常被 keep 住,大概率还在。若确实被裁,退而求其次搜路径字符串(`/api/`、`/v` 开头的常量),或者搜 OkHttp 的 `Request.Builder`/`.url(`/`.addHeader(` 构造点,顺着看拼 URL 的地方。转向:注解没了就从"URL 字符串常量"和"请求构造代码"两个正交入口反推接口。

### WebView / H5 混合应用
- 接口在 H5 的 JS 里,不在原生。找 WebView 加载的 URL(搜 `loadUrl`/`WebView`),分两种:(1) 加载远程 H5——直接抓包或访问那个 H5 站点,当 Web 目标打;(2) 内置离线 H5——在 assets 里,解出来读 JS。同时关注 JS Bridge(`addJavascriptInterface`/`@JavascriptInterface`),原生暴露给 JS 的方法往往是敏感能力(读文件、拿 token)。判据:混合应用的攻击面重心在 Web/JS,不在原生逆向。
- JS 混淆比原生弱得多:先 prettier 美化,再在 Chrome DevTools(通过 `chrome://inspect` 远程调试 WebView)里下断点动态调,运行时变量一目了然。JS Bridge 是额外突破口——如果原生给 JS 暴露了危险方法,可能构成本地文件读取/越权。转向:H5 逆向优先用浏览器调试(动态)而非静态读混淆 JS,并单独评估 JS Bridge 的越权面。

### Flutter 应用的特殊处理
- 认清 Flutter 的特殊性:业务逻辑编译进 `libapp.so`(Dart AOT),标准 IDA 没有 Dart 结构识别,SSL 也走自带 BoringSSL 不认系统证书。策略优先级:(1) 抓包用 flutter 专用 pinning 绕过(reFlutter 重打包,或 hook BoringSSL 的 `ssl_verify_peer_cert`);(2) 静态逆用 `reFlutter`/`Doldrums`/`blutter` 恢复 Dart 类结构。判据:Flutter 别用逆普通 so 的思路,要用 Dart 专用工具链。
- 重打包失败常因签名校验或完整性校验。转向:(1) 不重打包,直接 frida hook 目标进程的 BoringSSL 函数偏移(需先在 so 里定位偏移);(2) 若只要接口不要算法,让 App 在无 pinning 的老版本或降级环境跑;(3) 用 tun 层抓包配合证书注入。转向核心:Flutter 抓包卡住时,从"重打包"切到"运行时 hook so 偏移"。

### 加固壳的脱壳决策
- 先确认"值不值得脱"(前面分诊过)。值得的话,方案按环境选:(1) 有 root/frida 环境——用 frida-dexdump 或 FRIDA-DEXDump 内存脱壳,通用性好;(2) 有定制 rom/hook 框架——用 Xposed 系脱壳插件(如各类 dump 工具);(3) 整体加固用内存 dump,函数抽取型(vmp/抽取)加固更难,需要主动调用还原。判据:先分清是"整体加固"(dump 内存整块就行)还是"函数抽取/vmp"(要逐方法还原),两者难度差很多。
- 这是"函数抽取型/vmp 加固",内存 dump 只拿到壳、真实指令在运行时才回填或在 native 解释执行。应对:(1) 用"主动调用"类脱壳(遍历触发每个方法让它回填后再 dump);(2) 对 vmp 型,静态几乎无解,转向纯动态——frida hook 关键 native 方法拿输入输出,黑盒复现。转向:抽取/vmp 挡住静态时,彻底转黑盒动态,放弃"还原完整代码"这个执念,只求拿到目标数据。

### frida 连不上 / 被反调试检测
- 先确认是不是 frida 检测导致的闪退:frida 不启动时 App 正常、一 attach 就崩,基本坐实。常见检测点:扫描进程内 `frida`/`gum-js-loop` 线程名、扫端口 27042、检测 `/proc/self/maps` 里的 frida so、ptrace 反调试。应对:(1) 用 spawn 模式而非 attach,早期注入;(2) 改 frida-server 默认端口和特征名;(3) 用 magisk 隐藏(denylist)+ 反反调试脚本 hook 掉检测函数。判据:先看"attach 才崩"确认是检测,再针对性隐藏。
- 别死磕 frida。正交方案:(1) 换动态框架——用 Xposed/LSPosed 系(hook 层不同,检测点不同)或 ptrace 系调试器;(2) 换成静态——既然黑盒被封,回到 IDA 静态逆算法(累但确定);(3) 用模拟执行(unicorn/qiling)在纯净环境跑目标函数,不碰真实 App 进程就绕过了所有运行时检测。转向:运行时检测太狠时,退到"不跑 App"的静态/模拟执行维度。

### 抓到接口后如何转去打服务端
- 转服务端——客户端逆向的最终价值是服务端。拿到接口后立刻做:(1) 脱离 App 用 curl/repeater 直接请求接口,看要不要鉴权、参数校验松不松;(2) 找没鉴权的接口(很多内部/测试接口裸奔);(3) 试常见 Web 漏洞(未授权、越权 IDOR、注入)。判据:客户端只是"接口发现工具",真正的战果在服务端 API 的鉴权和逻辑漏洞。
- 这是"接口签名/防重放",绕它有两条路:(1) 逆出签名算法(前面的 native/so 逆向就是为这个),离线生成签名;(2) 不逆算法,用 frida 主动调用 App 内的签名函数当"签名 oracle"——hook 住 `sign()` 方法,自己喂参数让 App 帮你算签名。转向:签名挡路时,优先用"App 当签名机器"(frida 主动调用)而不是硬逆算法,省时且准确。

### 硬编码密钥的真实利用价值评估
- 评估三点:(1) 权限范围——是只读某 bucket 还是账号级全权限?云 SDK 的 key 权限差异极大;(2) 是否可脱离 App 使用——直接用对应云 SDK/API 拿这对 key 调用,能调通才算真;(3) 影响面——短信 key 可发短信(薅羊毛/钓鱼),存储 key 可读写/删他人文件(数据泄露/篡改),推送 key 可群发。判据:密钥价值 = 权限 × 可利用性,拿到就试着用它调一个无害只读接口验证有效性。
- 不一定。失效/降权的 key 仍有情报价值:(1) 暴露了后端用哪家云、哪些服务,勾勒基础设施;(2) 同一 App 里往往有多套 key(测试/生产、多环境),继续翻;(3) key 的命名和注释可能泄露内部命名规范、运维习惯。转向:单个 key 失效时,把它当"基础设施情报"而非"直接凭证",并横向找同类 key。

### 多环境/测试接口的挖掘
- 找"测试/预发/内部环境"。App 代码里常残留:测试域名(`test.`/`dev.`/`uat.`/`pre.` 前缀)、debug 开关、内网地址、被注释掉的旧接口。这些环境往往鉴权松、有调试接口、甚至连着内网。判据:开发者会为生产环境上锁,但常忘了给测试环境上锁,而测试环境的 URL 白纸黑字写在客户端里。
- 没断,这反而是好信号——说明它是内网资产。记下这个域名/IP,它是你"从外到内"的目标之一:(1) 若后续拿到 VPN/内网立足点,这就是横向目标;(2) 试试它是否有对外的边缘暴露(有时测试环境也挂了公网但没做 DNS);(3) 子域名/相似域名枚举,常挖出同批未防护资产。转向:内网测试域名访问不通时,把它归档为内网横向目标,并做同源资产枚举。

### 第三方 SDK 带来的连带攻击面
- 是,而且常被忽略。关注:(1) SDK 自己的 key/配置(埋点、地图、支付、客服 SDK 各有 key);(2) 有已知 CVE 的旧版本 SDK(如老的图片库、网络库、H5 容器有 RCE/任意读);(3) SDK 暴露的 exported 组件或 deeplink。判据:App 自研代码可能很严,但塞进来的第三方 SDK 良莠不齐,是"供应链侧"的软肋。
- 定位版本号(SDK 包名路径、`BuildConfig`、资源里的 version 字符串),然后查公开漏洞库/该 SDK 的安全公告。命中已知 CVE 就有现成 PoC 可复用。转向:当自研逻辑啃不动时,转向"组件/依赖版本"维度,用公开漏洞打第三方 SDK,往往比逆自研代码省力。

### exported 组件与本地攻击面
- 从 `AndroidManifest.xml` 的组件权限入手。列出所有 `exported=true`(或带 intent-filter 隐式导出)的 Activity/Service/Provider/Receiver,尤其 `ContentProvider`(可能任意文件读)、`WebView 承载的 Activity`(可能被 deeplink 打开加载任意 URL)。判据:exported 组件是其他 App(或攻击者)能直接触达的入口,是本地权限提升/数据泄露的经典面。
- 用 `adb` 直接构造 intent 触发(`am start`/`am startservice`/`content query`),把参数试出来;deeplink 型的用 `am start -d "scheme://..."` 打。看它接收哪些 extra、怎么用这些 extra(有没有当文件路径、当 URL、当 SQL 拼接)。转向:静态看不懂组件逻辑时,转 adb 动态构造调用实测,黑盒 fuzz 它的输入。

### deeplink / URL scheme 的利用
- deeplink 是"从外部可控地驱动 App"的通道。重点看参数怎么被处理:(1) 有没有把参数直接喂给 WebView(→ 打开任意 URL/XSS/本地文件);(2) 有没有当作 API 参数透传(→ 越权/重定向);(3) 有没有触发敏感操作(转账、授权、加好友)且没二次确认(→ 一键钓鱼)。判据:能被网页里一个链接静默触发的敏感能力,就是高价值 deeplink 漏洞。
- 攻白名单校验逻辑本身:常见缺陷有子串匹配(`indexOf("target.com")` 能被 `target.com.evil.com` 绕)、只校验 host 不校验 scheme、大小写/编码绕过、`@` 混淆。逆出校验函数,针对它的实现缺陷构造。转向:白名单挡路时,不硬闯而是审"校验逻辑的实现瑕疵",URL 解析类校验几乎总有绕过角度。

### 本地存储的敏感数据
- 找运行时落地的敏感数据:`/data/data/包名/` 下的 `shared_prefs`(常明文存 token/用户信息/开关)、`databases`(sqlite,可能存聊天/缓存/凭证)、`files`、缓存目录。需要 root 或 `run-as`(debuggable 应用)访问。判据:代码里的是"逻辑",本地存储里的是"真实运行后的凭证和数据",往往含可直接复用的登录态 token。
- 密钥在客户端(白盒):(1) 逆出本地加密的 key 和算法(常见 SQLCipher、自研 AES),很多把 key 也硬编码或用可预测因子(设备号+盐)派生;(2) 更省事——frida hook 数据"解密后/写入前"的那一刻,直接拿明文,不碰加密算法。转向:本地数据加密时,优先 hook 明文经过的内存点,而非逆加密算法。

### 登录态 token 的获取与复用
- 几个来源:(1) 抓包看登录后请求头/cookie 里的 token(最直接);(2) 本地 `shared_prefs`/db 里存的持久化 token;(3) frida hook 生成/读取 token 的函数。拿到后脱离 App 用 token 直接请求,验证服务端是否只认 token 不认设备指纹。判据:如果 token 无绑定(设备/IP)就能异地复用,越权/会话劫持面就成立。
- 分析绑定因子:请求里除了 token 还带了什么(设备指纹、时间戳签名、did)。这些因子也在客户端生成,同样可逆/可 hook:把设备指纹一起复刻,或用 frida 主动调用生成这些因子的函数。转向:token 有设备绑定时,把"绑定因子的生成逻辑"也纳入逆向范围,或用 App 当 oracle 现算。

### 请求体加密的接口
- 先判断加密位置和类型:是整体 body 加密还是字段级。定位加解密点:(1) 抓包工具里看密文格式(base64?),回代码搜相关调用;(2) 最快的方式——frida hook 网络库的 send/receive 前后,或 hook 加密函数,直接在"加密前/解密后"拿明文。判据:客户端能加密就必然能在本地解密,明文一定在内存里出现过,hook 那个瞬间。
- 两种落地:(1) 逆出算法和 key,在自己脚本里实现加解密,完全脱离 App;(2) 用 frida RPC 把 App 的加解密函数导出成远程可调用服务,自己的脚本调 App 来加解密(App 当加密机)。后者快得多且不怕算法复杂。转向:请求加密挡住重放时,把 App 封装成"加解密 RPC 服务"是最实战的绕法。

### 版本差异 —— 老版本 APK 的价值
- 找老版本 APK。旧版本往往:没加固或加固弱、没 pinning、debug 未关、接口和密钥明文。从第三方 APK 站/历史备份/自己的旧设备拿历史版本。用老版本抽出接口清单、算法、密钥,大概率新版后端仍兼容这些接口。判据:安全加固是逐步加上的,历史版本是"同一后端的低防护镜像"。
- 直接拿老接口打新后端验证——后端为了兼容老客户端很少下线旧接口,签名算法也常年不变。密钥若是服务端配置类的,新旧共用概率高。转向:新版逆向卡死时,退到"版本时间轴"维度,用防护最弱的历史版本做逆向,再拿结果打当前后端。

### 反编译产物可信度存疑
- 别信单一反编译器。dex2jar/jadx 在复杂字节码上会产生错误的 Java 反编译(尤其 try-catch、泛型、lambda)。交叉验证:同一方法用 jadx、CFR、smali 三方对照,以 smali(最接近字节码,几乎不会错)为准。判据:算法复现对不上,先怀疑反编译器译错了而不是自己逻辑错。
- 转黑盒验证:与其静态死抠,不如 frida hook 目标函数,喂已知输入拿真实输出,用这个"输入输出对"反过来验证/校准你的实现。运行时真值是唯一裁判。转向:静态复现反复对不上时,转向动态取真值当测试用例,逼近正确实现。

### 时间预算与放弃的判断
- 回到目标本身问"我到底要什么"。如果最终目的是打服务端,而接口清单已经通过抓包/老版本拿到了,那 vmp 里的算法只有在"需要离线批量构造签名"时才必要——若能用 frida 当签名 oracle 满足需求,就不必逆 vmp。判据:逆向深度要服务于打击目标,不是为逆而逆;能用更轻的手段达成同样效果就止损。
- 转向工程化黑盒:(1) 起多个 App 实例/多设备并发跑 frida oracle 提吞吐;(2) 用 unicorn/qiling 把签名 so 单独抽出来模拟执行,绕过 vmp 的运行时保护也不用理解算法;(3) 极端情况云真机农场批量。转向:算法逆不动但需要量产时,从"理解算法"转到"规模化调用黑盒"(多实例 oracle / so 模拟执行)。

### 无源 App(只有安装的应用,拿不到 apk)
- 从设备提取。`adb shell pm path 包名` 拿到 apk 在设备上的路径,`adb pull` 拉出来;分包应用(split apk)要把 base 和所有 split 一起拉。无 root 也能对普通应用这么做。判据:只要装着,就一定能从 `/data/app/` 或 `pm path` 拉出安装包。
- 分包不全会让反编译缺类——务必把 `base.apk` + 所有 `split_*.apk` 收全,合并成 apks/用 jadx 一起加载。若遇到 vdex/odex 优化产物,用 `vdexExtractor`/`baksmali deodex` 还原 dex。转向:设备提取的包出问题时,先确认"分包收全"和"deodex 还原",再进入正常逆向流程。

### 请求签名的重放与防重放
- 既然签名逻辑在客户端可控,防重放就形同虚设:每次请求前用 frida oracle 或本地复刻的算法,拿"当前时间戳 + 新 nonce"实时生成合法签名,就能无限发新请求。判据:防重放依赖服务端校验时间窗和 nonce 唯一性,但只要你能实时生成合法签名,就永远在时间窗内、nonce 永远新。
- 工程化处理:客户端每次生成随机 nonce 碰撞概率极低,失败重试即可;时间窗短就把签名生成和请求发送的链路做低延迟(本地复刻算法而非 frida 往返)。若服务端对同一账号有频率限制,则转向多账号轮换。转向:防重放的工程细节挡住量产时,用"本地实时签名 + 多账号/多 nonce 轮换"解决,而非纠结绕过校验。

### 混淆字符串/密钥的运行时还原
- 别静态还原每个解密调用(累且易错)。既然运行时会解密成真值,直接动态取:frida hook 那个"字符串解密函数",打印所有传入传出,一次运行就能把全 App 的隐藏字符串(密钥、URL、算法参数)全 dump 出来。判据:字符串加密只防静态扫描,挡不住运行时 hook 解密出口这一招。
- 换 hook 层级:hook 更底层的通用点——如 `String` 构造、`new byte[]`→`String`、或加解密 API(`Cipher.doFinal`)的返回,所有解出来的明文都会流经这些底层,广撒网必有收获。或用 frida 内存搜索,运行一会儿后在堆里搜特征。转向:没有集中解密出口时,把 hook 点下沉到语言/系统底层公共 API,或转内存扫描。

### 从 App 逆向到内网入口的衔接
- 做资产与凭证的归并整理:(1) 所有内网/测试域名 → 内网目标清单;(2) 所有硬编码凭证(db 账密、云 key、api token)→ 凭证库,标注适用系统;(3) 有 RCE/任意读的接口 → 直接立足点候选。把这些映射成"哪个凭证能开哪扇门"。判据:App 是"外网信息富矿",逆向的终点是产出"一张能通向内网的凭证-资产地图"。
- 按"直达程度"排序打:先打无鉴权/弱鉴权且有危险功能的接口(可能直接 RCE/读文件),再试硬编码 db/服务账密能否直连(数据库、后台、云控制台),最后才是需要横向铺垫的。任一命中就有了立足点,再从立足点回头看那些内网域名。转向:信息过载时,用"这条凭证/接口能否一步拿到执行或读取能力"来排序,单点突破而非全面铺开。

### 签名校验 / 完整性校验阻止重打包
- 这是签名校验(APK signature/completeness check)在起作用。先定位校验点:App 启动早期读自身签名(`getPackageInfo`/`signatures`)与内置值比对。应对:(1) 用 frida hook 掉签名获取函数,让它返回原始签名(动态绕过,不改包);(2) 逆出内置的期望签名值,重打包后 patch 掉比对逻辑。判据:重打包被拦时,优先用 hook 绕签名校验,避免和完整性校验硬碰。
- 放弃重打包这条路,转"不改包"的动态注入:用 frida/LSPosed 在运行时直接 hook 目标逻辑,完全不碰 APK 文件,签名和完整性校验就都无从触发。转向:多重完整性校验封死重打包时,从"改包"彻底切到"运行时 hook",绕过一切静态篡改检测。

### root/环境检测拦住动态分析
- root 检测常见手段:查 `su` 文件、`which su`、检测 magisk 包名/路径、检测 `ro.debuggable`/`ro.secure`、挂载点异常。应对优先级:(1) 用 magisk 的 denylist/隐藏模块(如 Shamiko)对目标包隐藏 root;(2) frida hook 掉 root 检测函数(搜 `su`/`superuser`/`magisk` 字符串定位);(3) 关掉可疑的调试属性。判据:先用 magisk 隐藏这类"系统级方案",覆盖大多数检测。
- 换赛道:(1) 用未 root 的真机 + 无侵入手段——如厂商的 debuggable 版本、或仅靠抓包(配合网络层 pinning 绕过而非进程注入);(2) 用可控的定制模拟器/rom;(3) 干脆转纯静态逆向,不进动态环境。转向:强环境检测封死动态时,退到"无 root 真机抓包"或"纯静态"这两个不触发检测的维度。

### 小程序/RN/Cordova 这类跨端容器的接口抽取
- 认清"逻辑不在 dex 在脚本包"。定位脚本资源:RN 找 `index.android.bundle`、Cordova 找 `assets/www/`、小程序找对应的包文件。把脚本 dump 出来 → 美化/解包 → 里面就是完整的接口调用、参数拼装、甚至密钥。判据:跨端容器把业务逻辑从原生搬到了 JS/脚本层,逆向重心随之转到脚本资源。
- 两条路:(1) 动态——让容器把脚本加载进内存后 hook 内存拿明文脚本(加密包运行时必然解密),或直接远程调试容器的 JS 引擎(如 RN 的 debug 通道);(2) 找加载器代码,逆出解包/解密逻辑。转向:脚本包静态解不开时,转向"容器运行时",在脚本被引擎执行前的内存里截明文。

### 非 HTTP 协议 / protobuf 二进制接口
- 先识别是不是 protobuf(特征:字段号+wire type 的紧凑编码)。有两条获取结构的路:(1) 逆向找 `.proto` 生成的类——搜 protobuf 运行时(`GeneratedMessage`/`parseFrom`/字段号),反编译的 message 类直接给出字段定义;(2) 用 protobuf 盲解工具(如 protobuf-inspector)把二进制解成字段号+值的树,再结合语义猜。判据:protobuf 接口的"schema"就在客户端类里,不用猜,逆出 message 定义即可结构化。
- 回到"编解码点"做黑盒:frida hook 序列化(打包发送前)和反序列化(收到后解析前)的函数,拿"结构化对象 ↔ 二进制"的对应关系,不用理解协议格式也能读写。若要脱离 App 构造,用 App 的编解码函数当 RPC 服务。转向:私有二进制协议看不懂时,不逆格式而是 hook 编解码两端,拿对象态而非字节态。

### 客户端证书 / mTLS 双向认证
- 客户端证书必然打包在 App 里(白盒)。定位它:找 `assets`/`res/raw` 里的 `.p12`/`.pfx`/`.bks`/`.jks` 证书文件,以及代码里加载 KeyStore 的地方(搜 `KeyStore`/`SSLContext`/`.p12`/`loadKeyStore`)。拿到证书文件和它的加载口令(口令常硬编码在附近),把客户端证书导入你的抓包代理,就能完成双向握手抓包。判据:mTLS 的私钥在客户端,能逆出证书+口令就能冒充客户端。
- 绕过"导出证书"这个执念:(1) frida hook `SSLContext`/`TrustManager`/`KeyManager` 的初始化,或直接 hook 加密收发点,在应用层拿明文,不碰握手;(2) 用 mitmproxy 的上游证书透传 + frida 把客户端证书校验和 KeyManager 一起接管。转向:mTLS 私钥不可导出时,从"在代理侧重放握手"切到"在 App 进程内 hook 明文收发",跳过整个 TLS 层。

## C/S架构抓包与协议分析

### 起手三问:先抓包 还是 先逆向 还是 先看权限清单
- 三条路并行判断成本:(a) 先透明代理抓一遍看流量走不走 HTTP,20 分钟能出结论;(b) 拿 apk/ipa 静态看 AndroidManifest / Info.plist、看 usesCleartextTraffic、network_security_config、有没有 pin 声明,10 分钟出结论;(c) 看有没有公开的 API 文档或 web 版同源接口。三条同时开,谁先出线索走谁。
- 优先补齐【指纹】:APK 用 apktool + jadx 打开,搜关键字 okhttp/retrofit/pinner/certificate/x509/protobuf/grpc/websocket/xxtea/aes,15 分钟内定位它的网络栈到底是啥;协议栈定了,后续所有工具选择才有依据。
- 转到运行时:装真机,先跑一遍抓 logcat,看崩溃/日志泄露;同时用 frida-ps / objection 探测运行时进程,能不能 attach 决定后续所有的 hook 策略。
- 正交转向:不打客户端,打服务端。用抓到的哪怕一条请求,提取域名/接口路径,直接对 web 面/H5 版/小程序版做接口枚举——这些通常共用后端,pin 更弱。
- 判据:2~4 小时内没能让明文流量出现在代理里 + 静态高度混淆 + 无越狱 iOS。这时继续磕客户端的边际收益迅速下降,直接转打后端更划算。

### HTTPS 装证书后 App 一启动就断网
- 三种可能同时排查:(1) App 有 SSL Pinning;(2) App 走了 SNI 或走了非 HTTP 协议根本没经过代理;(3) 系统级用户 CA 在 Android 7+ 不被 App 信任(需要装到系统 CA 或改 network_security_config)。用 mitmproxy 的 tls_passthrough 观察握手是不是被客户端主动 RST。
- 大概率是客户端 pin 校验失败主动断。看 logcat 有没有 SSLHandshakeException / certificate pinning failure / trust anchor 类日志,这类堆栈就是 pin 命中的铁证。
- 说明 App 走了自己的 TCP/UDP 通道或用了 SNI over TLS 之外的协议(比如 QUIC/自建协议)。转向抓 tcpdump 看真实端口和协议特征。
- 优先 objection --gadget xxx explore + android sslpinning disable 一把梭,通杀常见 okhttp / trustmanager / conscrypt,通率 60% 以上;不通再上定制 frida 脚本。
- 转向【native 层】,pin 校验被下沉到 so 里(SSL_CTX_set_verify / SSL_get_verify_result)。用 frida 的 Interceptor.attach + Module.findExportByName 找 boringssl 的 SSL_verify 函数直接返回 1。
- 正交转向:不绕 pin,而是【替换服务端证书链】——如果 App pin 的是根 CA 或中间 CA 的公钥,而不是叶子证书,可以拿系统 CA 签一张同 CN 的证书;或者直接【降级协议路径】,看 App 有没有 HTTP fallback(某些 App 判断到 HTTPS 反复失败会回落到 HTTP)。

### 判断 SSL Pinning 的具体类型
- 分四层排查:(a) Java 层 X509TrustManager 自实现;(b) OkHttp CertificatePinner;(c) Conscrypt/TrustManagerImpl 层挂 hook;(d) Native so 里 BoringSSL/OpenSSL 的 SSL_CTX_set_verify 或自写校验。用 frida 逐层打日志,哪一层进了 checkServerTrusted / verify 谁就是主战场。
- 说明 pin 在更早的阶段——可能是【证书链解析前】的原始 DER 字节比对,或者干脆比对了 SPKI 哈希。转向 hook read/recv 或 SSL_read 看握手阶段的原始字节,定位比对逻辑。
- 转向业务层反调,搜 verifySign / checkResponse / RSA.verify,这时候光绕 TLS 层没用,得连业务响应也一起伪造签名。

### 双向 TLS(mTLS)客户端证书从哪来
- 提取客户端证书和私钥。三个可能藏点:(1) apk/ipa assets 里的 .p12/.pfx/.bks/.jks 文件;(2) 硬编码在 so 里的 DER 字节;(3) 运行时从服务端下发后存 keystore。先 grep -r "BEGIN CERTIFICATE" 和 grep 特征字节 30 82(DER 头)。
- hook KeyStore.load 的 char[] password 参数直接打印;或 hook PKCS12 相关调用把 password 拦下来。iOS 上 hook SecPKCS12Import。
- 转向复用会话:hook SSLContext.init 后拿到已经初始化好的 KeyManager,导出内存里的 PrivateKey.getEncoded(),或者直接把整个 SSLContext dump 出来在自己代理里复用。
- 正交转向:不复用私钥,而是【把设备变成签名预言机】——保持 App 进程活着,让 App 帮你完成 TLS 握手或数据签名,自己只操纵它发什么(通过 frida rpc / 中间人劫持业务函数入参)。

### 抓到明文了但 body 是密文
- 看长度和熵。(a) 长度是 16 的倍数 → 大概率 AES-CBC/ECB;(b) 长度不定但有固定前 12/16 字节 → GCM/CCM 带 nonce;(c) 前面有一段 128/256 字节的定长块 → RSA/ECDH 包裹的 session key;(d) 高熵完全随机 → 已经是最终密文,得找密钥来源。
- hook 加密函数入口。搜 SecretKeySpec/Cipher.init/Cipher.doFinal(Java),CCCryptorCreate(iOS),EVP_EncryptInit_ex(native),把 key 和 iv 打出来。抓到 key 就能离线解一切。
- 转向【不逆向,只观察数据流】:hook 网络出口(SSL_write / send)和加密函数出口的字节,同时 hook 明文入口(App 里业务层调用 encrypt 前的 String 参数),从明文到密文的路径不用理解代码,把两头字节对齐就等于知道加解密结果。
- 正交转向:把 App 变成【加解密预言机】。写 frida rpc,给它任意输入让它返回加密结果 / 解密结果,自己在外部构造攻击 payload,不需要知道算法。
- 如果 2~3 小时无法定位到 key,而 App 又能持续被 hook 当预言机用,直接转成预言机模式往前推——省下的时间打业务逻辑。

### 请求签名字段(sign/token)反向定位
- 三个入口同时下钩:(1) hook java.security.MessageDigest.update/digest 打 MD5/SHA 输入;(2) hook javax.crypto.Mac.doFinal 抓 HMAC 输入;(3) frida 搜 "sign" / "signature" 字符串引用。签名生成前必有一次 update,把 update 的输入按调用顺序拼起来就是签名原文。
- 用【回溯法】——先取 sign 的值,在 hook 里筛"哪次 digest 的返回值等于这个 sign",那一次的输入就是签名原文。
- 从字符串常量反推:搜 magic 数(比如 xxtea 的 0x9E3779B9)、搜 salt 字符串、搜与用户信息拼接的固定前后缀。native 层就搜 .rodata。
- 逐字段对齐。写脚本枚举:时间戳精度是秒还是毫秒?nonce 是不是 UUID?deviceId 是 IMEI 还是 androidId 还是自建 UUID?字段顺序按参数名字典序还是按接口固定顺序?一次差就检查这四点。
- 存在【隐藏字段】——签名原文里混进了没在请求里出现的东西(app 版本、渠道号、上一次响应的 token)。转向 dump 签名函数调用栈上下文所有 String 变量,一定能找到。
- 转预言机模式:hook 签名函数,喂任意原文得任意签名,自己在外部构造。

### 私有二进制协议 从零逆向
- 找【长度前缀】和【magic】。前 4 字节看是不是等于剩余长度(大/小端都试),前 2/4 字节看是不是固定 magic(比如 0xDEADBEEF、0xAABBCCDD)。找到帧边界才能谈其他。
- 观察多个连接的首字节分布,通常头部结构一致。用统计法:每条消息的前 N 字节做频次分析,固定值的位置是 magic/type,变化但相关的位置是 length/seq。
- 结合 App 逆向。在 native 层 hook write/send 前的 buffer 构造函数,通常有 pack_uint32 / write_varint 之类的辅助函数,里面把 tag 和 value 分开写入,hook 它们就能重建 tag 语义。
- hook 客户端的 EC_POINT_mul / X25519 / DH_compute_key,拿到 shared secret 就能解后续所有帧。ECDH 曲线看 native 里搜 P256/curve25519。
- 前 3 字节和第 5~10 字节和标准协议 magic 对比一遍,能省几天。protobuf 序列化的特征是 tag<<3|wiretype,首字节常是 0x08/0x10/0x1A。
- 正交转向:观察【服务端行为】。不同请求引发不同响应大小、不同延迟,可以推断协议结构。或者查这家厂商有没有开源过类似 SDK / 有没有 GitHub 泄露的老版本代码。

### protobuf 无 proto 文件字段还原
- 用 protoc --decode_raw 或 blackboxprotobuf 先把字节解成 field number + wiretype + value 三元组树。此时字段【类型】和【嵌套结构】就出来了,只差字段名。
- 不影响构造,只影响可读性。攻击时按 field number 就能构造。字段名只在做业务语义猜测时有用。
- 从 App 侧反查:jadx 里搜 protobuf 生成的类(带 GeneratedMessageLite 或 protobuf 相关基类的),类里的字段名映射到 field number,直接读得懂。或者 hook protobuf 类的 getXxx() 方法看返回值。
- 转向观察相关性:发一次请求改一个参数(比如登录改用户名长度),看 protobuf 里哪个字段变化,一一对应。
- 用差分抓包 + 变量固化——每次只改一个变量,连续抓 10 组样本,做字段级 diff,只有那个字段在变的就是目标。

### gRPC / HTTP2 抓包
- mitmproxy 支持 HTTP/2,payload 前 5 字节是 gRPC 帧头(1 字节压缩标志 + 4 字节长度),后面是 protobuf。按 protobuf 流程解。
- 走 mTLS 那一条链的解法,把客户端证书搞出来复用。
- 特征是 content-type: application/grpc-web 或 application/connect+proto。用对应 proxy(比如 Envoy 或 grpcurl)做转发,普通 mitmproxy 可能截不干净。

### WebSocket 长连接抓与重放
- 用 mitmproxy 的 websocket 模式,或 Charles/Burp 的 WS 面板,能显示每一帧文本/二进制。TLS 绕过后 WS 帧就直接可见。
- 走【body 密文】那条链,先定位 WS onMessage / send 前后的加解密函数。
- 不能离线重放,得【维持一个真实连接】。写脚本:先让 App 建连,拿到 sessionid / cookie,然后自己用 wscat / websockets 库接管连接,或者让 App 保持在线自己用 frida 注入指定消息。
- hook 客户端的 send 函数拿到当前 seq,自己接管时从这个 seq 继续;或干脆全程通过 frida rpc 让 App 帮发。

### QUIC / HTTP3 抓不到
- 三条路:(1) 强制降级——iptables/防火墙 drop UDP:443,App 通常会回落到 HTTP/2 over TCP;(2) 用支持 QUIC 的 mitm(比如 mitmproxy 新版、或专用 QUIC proxy);(3) 用 SSLKEYLOGFILE 环境变量导出会话密钥后 Wireshark 解密。
- 转向 hook 客户端 QUIC 库(常见 cronet / quiche),在应用层拿明文,不在网络层解密。
- 直接 hook cronet 的高层 API(UrlRequest.write / onResponseStarted),在这一层字节还是明文。

### 模拟器识别导致无法调试
- 判断它检测什么:build.prop 里 ro.product.model / ro.hardware / ro.kernel.qemu、/dev 下的 qemu 相关设备、CPU 信息里的 Goldfish/Ranchu、传感器数量、蓝牙、SIM 卡。用 magisk + 修改 build.prop 或 frida hook Build 类的静态字段。
- hook __system_property_get,把 qemu 相关的 key 返回值全篡改。或者干脆上真机+root,一劳永逸。
- 大概率检测到了 magisk/root/frida。转向 hidden 方案:Magisk DenyList、Zygisk、shamiko;frida 用 frida-gadget 静态注入而不是 attach。
- 正交转向:不修客户端环境,而是【拿一台真实干净设备】做真机操作 + 用 tcpdump/pcap 在网络层抓,不动客户端进程,pin 依然要处理但检测这一关直接绕开。

### Root/越狱检测让 App 拒启
- hook 常见检测点:File.exists 判 /system/xbin/su、Runtime.exec("su")、getprop ro.build.tags 是否 test-keys、PackageManager 查 Magisk/Xposed 包名。iOS 类似:stat /Applications/Cydia.app、fork() != -1、dyld 里搜 substrate/substitute。
- 上成品:RootBeer / anti-detect frida script、objection android root disable、iOS 上 A-Bypass / Shadow 越狱检测绕过插件。8 成 App 直接过。
- 抓字符串定位那个 SDK 的检测函数,一般叫 checkEnv / isSafe / getSecInfo,返回 bool 或错误码,hook 强制返回"安全"。
- 转向【劫持后续消费点】——不管它怎么检测,最后一定要根据结果决定"退不退",找那个 System.exit / abort / 弹窗调用点,把上游条件短路。
- 正交转向:不 root,用【无 root 方案】——iOS 用 sideload + TrollStore、Android 用 VirtualApp/太极 阳/Xposed 无 root 方案让 App 跑在受控容器里。

### Frida 被检测/被杀
- 常见检测:/proc/self/maps 里搜 frida/gum/gadget、扫描端口 27042、检测 D-Bus、检测线程名。用 frida-gadget 改端口 + 改进程/线程名 + hook 相关 syscall(openat 拦 /proc/self/maps 请求返回过滤后的内容)。
- 换 hook 引擎:用 Xposed / LSPosed(基于 zygote,不注入 gadget),或者用 stalker + 硬件断点这种不侵入的方案。
- 转 unicorn/qiling 做离线仿真,把 so 里的加密函数拉出来在自己进程里跑,不需要动 App 进程。适合"只想解某个函数"的场景。
- 正交转向:整 App 逆向找纯算法实现,重写一份 Python/JS 版本;或者拿一台犯规设备当预言机,通过 adb + socket 让它帮算。

### 硬编码 key 找不到 全靠运行时组合
- 三种拼法排查:(1) 用户信息 + 常量 salt 拼哈希;(2) 服务端首次响应下发;(3) 从 native 里的字节数组解密出来。分别 hook Cipher.init 的 key 参数、hook onResponse 里的字段解析、hook so 加载时的解密函数。
- 一定有【引导协议】——通常首个请求用固定 key(硬编码/RSA 加密的临时 key)完成握手,之后切换到 session key。找那个引导包的加密函数,那里是死点必然可解。
- 放弃离线,走【实时代理】模式:mitmproxy addon 在中间拿到 key 后当场解密,不追求离线可重放。
- 把 key 落地——hook Cipher.init 时把 key + 请求 id 存 sqlite,后续离线分析用请求 id 反查 key。

### iOS 无越狱环境如何抓
- 三条路:(1) 用 sideloadly / AltStore 重签一个带 SSKS(SSL Kill Switch)dylib 的版本,把 pin 干掉后再装到普通设备;(2) 用 TrollStore(特定 iOS 版本)几乎等价越狱;(3) 找一台过保的旧 iPhone 直接越狱。
- 转 hook 检测点:代码签名验证一般走 SecCodeCopySelf 或直接读 __TEXT 段哈希。dylib 层面 hook 掉。
- 正交转向:Android 版本通常和 iOS 共用后端 API,抓 Android 就等于抓了协议。除非是纯 iOS 独占功能。

### 客户端反重放 (timestamp+nonce+sign) 挡住重放
- 三个字段是抵抗因子:timestamp(有效期一般几秒到几分钟)、nonce(单调递增或随机去重)、sign(前两者的哈希)。要重放必须能【重签】,而重签需要 key。回到"签名字段定位"那一条链。
- 检查 nonce 策略。如果是服务端存了 nonce 集合去重,同一个 nonce 只能用一次——每次重放必须换新 nonce。如果是客户端单调 seq,得预测服务端记录的最新 seq。
- 转向【会话内构造】——不用离线重放,而是接管当前 App 的会话:hook 或 mitm 修改【当前正在发送】的请求内容,timestamp/nonce 都用 App 自己生成的合法值。

### JSBridge / WebView 混合应用抓包
- WebView 有代理设置就走系统代理(容易);pin 通常在 WebViewClient.onReceivedSslError 里 proceed,好绕。真正的活儿在 JSBridge——native 和 JS 通信的接口就是攻击面。
- 搜 addJavascriptInterface,把注册的对象名和方法列出来;iOS 上搜 WKUserContentController.add。枚举完直接从 JS console 里调用,权限往往超预期。
- hook shouldInterceptRequest / shouldOverrideUrlLoading 打印所有 URL,反向出协议格式。
- 转向【劫持可信 H5 域】——中间人替换该域返回的 JS,把你的 payload 塞进去;或者利用 WebView 允许 file:// 加载本地资源的漏洞。

### 抓包环境正常但业务功能异常
- 大概率触发了【风控上报】。App 在异常环境下故意让功能失败,不给你可用的返回样本。看有没有额外请求发到风控接口(常见几家云厂商的风控 SDK 域名)。
- 三种打法:(1) hook 上报请求让它常返回"环境正常";(2) hook 上报结果处理,让业务层永远拿到 safe;(3) 干脆断网上报——iptables 挡住那个域名,某些 App 断网时会 fallback 为"信任"。
- 转向【设备指纹伪造】——统一伪造 IMEI/androidId/mac/ 屏幕分辨率/时区,让服务端认为是同一台常规设备。
- 正交转向:换真机 + 不抓包,用【物理层记录】——手机屏幕录像 + adb logcat + Charles 只作为 http 观察方(不解 TLS),拿到能跑的样本再离线分析。

### 短连接 vs 长连接混跑
- HTTP 走标准代理;长连接一般 socket 或 WS,需要抓包工具支持任意 TCP。用 mitmproxy 的 tcp mode + wireshark 双工具。
- 走"私有二进制协议"那条链。TLS 绕过后进入应用层字节流分析。
- 抓包顺序很重要——先记录短连接响应,再看长连接首个握手包里是否包含相同 token,建立映射关系,后续用短连接的 token 撬长连接。

### 客户端把大量业务放本地,服务端接口很薄
- 天赐良机——直接篡改本地或篡改请求。判断哪些字段是"客户端算出来给自己看的",哪些是"要传回服务端的"。前者改本地即可,后者要看服务端信不信。
- 那么客户端本地篡改只能骗自己 UI。转向找服务端【读取本地数据后不校验就用】的接口,通常在支付/下单/积分兑换等业务中。
- 转向业务逻辑漏洞——竞态、金额传负数、优惠券二次核销、订单状态越权。这类跟抓包关系反而不大。

### 心跳/keepalive 结构逆向
- 有——心跳里常包含时间同步、会话 token、位置或设备信息,是研究协议头结构的天然样本。抓 20 个心跳做 diff,变化位就是【动态字段】,固定位是【协议骨架】。
- 那它只是保活作用。转去看【心跳后紧跟的第一个业务包】——通常握手 / 补包会在心跳建立后触发。
- 转向严格保持网络时序:代理不要人为延迟,或者用透明代理(不走 proxy 而是路由改写)减少可观测差异。

### TLS 指纹 (JA3/JA4) 识别客户端环境
- 特征:真实 App 走能通,自己 curl/burp 走的握手就 403。判据是响应差异只出现在【重放方】不同时。
- 用 curl-impersonate / mitmproxy 的 tls_start hook 或专门伪造指纹的库(比如 utls),把 client hello 里 cipher_suites / extensions / groups 顺序调成和真机一致。
- 转向【物理设备中转】——在真机上部署代理 App(Termux + mitmproxy 或自建 socks),外部机器请求经这台真机出网,天然指纹一致。

### 完全逆向不动 转向服务端接口攻击
- 判据:如果攻击目标是"访问服务端数据/权限",客户端只是入口,那么它不动了就转打服务端。因为服务端通常是团队里更薄弱的一环。
- 从其他信息源:(1) H5/小程序/Web 版通常有 open api;(2) 抓到的哪怕一条明文请求都能作为种子做接口枚举;(3) Github/搜索引擎搜域名 + swagger/openapi/actuator/druid。
- 转向【子域名/边缘服务】——主域名严防,子域测试/管理/内部/文档站往往裸奔。递归子域枚举 + 端口扫描。
- 客户端不动 + 服务端所有暴露面都无缝隙 + 无社工/供应链入口。这时候按红队规则记录、留存证据、写不可利用结论,不硬打不合规目标。

### 抓包时 App 有主动检测代理设置
- App 用 ProxySelector / System.getProperty("http.proxyHost") 或 NetworkInfo 检测。绕法:用【透明代理】而不是系统代理——iptables redirect 到 mitmproxy 的 transparent 端口,App 完全感知不到。
- 转向【网关级抓包】:把手机连到自己控制的 WiFi,在网关(OpenWrt + tcpdump / mitmproxy)抓,App 从任何角度看都是正常出网。
- 回到 pin 绕过链。抓包工具层面已经透明了,剩下的就是 pin 的正面对抗。

### 定位加密函数在 Native 层的具体地址
- 用行为定位——hook libc 的 send/write,拿到密文的调用栈(Thread.backtrace),栈里最上层的 so 地址就是加密函数附近;偏移到符号表(哪怕 stripped 也有一定范围)。
- 说明中间有异步(线程/handler)分割。改为 hook Java 层能触发加密的最上层调用(比如 request 构造),再顺着 JNI 调用往下追。
- hook RegisterNatives 本身,把 (name, signature, fnPtr) 三元组打印出来,直接得到 java 方法名到 native 地址的完整映射表。

### 抓到数据后如何优雅构造 Fuzz
- 优先级:(1) 数值类型(id、amount、offset、limit)——边界、负数、超大;(2) 字符串——SQLi/SSTI/XXE 特征;(3) 状态字段(status、role、type)——越权;(4) 未在文档里出现但客户端偶尔带的隐藏字段(debug=1、mock=true)。
- 固定基准。先发一次已知合法请求确认签名和链路都好,再单独改一个字段,响应有差异就是这个字段的语义反馈。控制变量法。
- 转专项——上 sqlmap 或自写盲注,针对该参数;把签名部分做成可自动重算的中间件(mitmproxy addon),sqlmap 的每个请求都自动重签。
- 正交转向:降低速率 + 走多账号/多 IP 轮换;或者放弃通用 fuzz,精读文档/接口做定点漏洞挖掘。

### 客户端有热更新/远程配置
- 保存下来。里面可能包含新接口、测试功能、隐藏配置、调试开关。热更新包解密 key 通常也在客户端。
- 若目的是【读】就够了,不需要篡改;若要投毒,转向 hook 校验函数返回 true。
- 转向修改客户端上报的 user_group / abtest_id / version 参数,让服务端下发实验组配置。

### 分析多设备/多账号相关的会话隔离
- 说明服务端做了设备-账号绑定校验。改 deviceId 需要连带改 pushToken、androidId 等全套指纹,单改一个不够。
- diff 出所有字段,分类:【真正的会话凭证】(token)、【设备维度】(deviceId, uuid)、【业务维度】(uid, roleId)。要跨账号访问只需前两类整体替换。
- 转向【获取 B 账号真实设备信息】——如果目标是拿数据不是攻击 B,别硬冒用,而是找【垂直越权】(用 A 账号访问 B 的资源 id)。

### 抓到看起来是密文实际是压缩
- 别急着当加密。看前 2 字节:0x1F8B 是 gzip、0x789C/0x78DA 是 zlib、0x28B52FFD 是 zstd、0x04224D18 是 lz4。有些 App 会剥掉 magic 直接传 raw deflate,试试直接 inflate(-15) 解。
- 那压根不是加密,只是压缩。攻击者赚到——直接分析即可。
- 那是"压缩后加密"或"加密后压缩",按加密链继续走。

### 决定用 Frida 还是 Xposed 还是 静态 patch
- 场景决定:(a) 短期调试/多次尝试 → frida,快速迭代;(b) 长期使用 + 多次启动 → xposed/lsposed,持久稳定;(c) 分享给别人用/不想装 root → 静态 patch apk 重打包。
- 转 frida-gadget 静态注入(把 frida runtime 打包进 apk),规避运行时检测。
- 静态 patch smali 是最稳的,但要过签名校验——重签名后需要绕签名检测(hook PackageManager.getPackageInfo 的 signatures 字段返回原签名)。

### 数据关联分析 一次操作背后有多少请求
- 按响应体大小、状态码、路径关键字排序。真正干活的接口一般带业务动词(order/create/submit/pay/confirm),辅助接口带日志/上报动词(report/track/log/stat)。
- 建立依赖链——手动执行一次,记录每个请求的输入输出关系,标出哪些字段是"上一个响应带下来的"。这就是完整业务流,重放时必须按序。
- 尝试。如果服务端每一步都会写状态(sessionStorage/redis),缺前置就报错;如果只是客户端自己的引导,直接跳过。判据:响应错误信息里有没有"上一步未完成"类语义。

### 抓包环境正常但只有某类请求上不去
- 该接口可能:(1) 走了独立域名的 pin;(2) 用了不同的加密通道(比如支付走独立 SDK);(3) 强制使用某个 IP 段/CDN。分别用 nslookup + tcpdump 定位。
- 单独绕它——支付 SDK 通常有自己的 pin 和加密,hook 目标是那个 SDK 的类,不是宿主 App。
- 正交转向:不打这个接口,查它的【上游/下游】——支付一定有下单前的接口、下单后的接口,前后两端往往鉴权弱,可以从那里横切。

### 判断某字段是【时间戳】还是【递增 id】还是【随机 nonce】
- 长度判定——10 位是秒级 timestamp,13 位是毫秒。多次采样看差值,差值等于两次请求的实际间隔 → 时间戳;差值极小且总在递增 → seq;差值杂乱 → 随机 nonce。
- 可能是 timestamp+随机后缀,或纳秒级 timestamp,或雪花算法 id。看高位是否跟着时间走。
- 大概率是 uuid 变体或客户端 request id,通常只用于日志追踪,不参与鉴权。
- 二分测试——把该字段清空发一次,或改一个字节发一次,看响应:(a) 直接成功 → 服务端不校验此字段;(b) 报签名错 → 参与签名但未必参与鉴权;(c) 报"过期/重复" → 参与反重放。据此决定要不要花力气伪造。

## Frida/hook动态分析决策

### 拿到一个未知 APK/IPA 先做什么
- 先做静态侦察建立地图,再决定 hook 什么。顺序:解包看目录结构、`AndroidManifest.xml`(权限、Activity/Service、`android:debuggable`、`networkSecurityConfig`)、identify 语言栈(Java/Kotlin/Flutter/RN/Unity/原生 so)。判据:如果 `lib/` 下全是 `libflutter.so`/`libil2cpp.so`,说明业务逻辑不在 Java 层,后面 hook 策略要整个换维度。别一上来就 `frida-trace`,先知道逻辑在哪一层。
- 反编译(jadx/apktool)后看 Java 代码密度和 `System.loadLibrary` 数量。如果关键函数体是 `native` 声明、Java 层只是壳,或大量 JNI 调用,逻辑沉到 so 里了。此时 Java hook 只能看到入参出参边界,内部得上 native hook(`Interceptor.attach` + 模块基址+偏移)。
- 转动态。先用广谱 hook 撒网:hook `javax.crypto.Cipher`、`Mac`、`MessageDigest`、`java.util.Base64`,把每次调用的算法名、key、iv、明文/密文 dump 出来。让运行时告诉你它用了什么,而不是逆向死磕。
- frida-server 版本必须和 host 端 frida 版本严格匹配,架构(arm64/arm)要对。root/越狱环境、SELinux、frida-server 端口(默认 27042)。判据:`frida-ps -U` 能列进程说明通道通了。

### App 直接检测到 root/越狱就退出
- 这是 root/越狱检测。先定位检测点:hook 常见指示函数——`Runtime.exec`(找 su)、`File.exists`(查 /system/xbin/su、Magisk 路径)、`getprop`(ro.debuggable、ro.secure)、`PackageManager` 查已知 root 管理器包名。判据:哪个函数返回后紧接着走了退出分支,那就是检测点。
- 检测通常多重冗余。别一个个 hook,改用成熟去检测方案:Magisk Hide/Zygisk + DenyList、或 frida 脚本批量 stub 掉一类检测。同时 hook `System.exit`/`Process.killProcess` 兜底——即使检测触发,拦住它的自杀动作。
- 转 native 维度。检测逻辑在 so 里直接 `fopen("/system/bin/su")` 或读 `/proc/mounts`。hook `libc` 的 `fopen`/`open`/`stat`/`access`,对敏感路径返回 ENOENT。这是绕过底层检测的正交打法。
- 见"App 检测到 frida 注入"那条,这属于另一个正交问题,先把 root 检测和反 frida 分开处理,别混在一起调。

### App 检测到 frida 注入直接崩溃
- 先确认是不是 frida 检测:用 spawn 模式而非 attach,看崩在启动还是启动后。常见检测:扫描 `/proc/self/maps` 找 `frida`/`gum-js-loop`/`gadget` 字样、扫端口 27042、检测 `frida-server` 进程名、检测线程名 `gmain`/`gdbus`。判据:改用非默认端口 `frida-server -l 0.0.0.0:PORT` 后不崩了,就是端口检测。
- 用魔改版 frida(改掉内存中的特征字符串、改 pipe 名)、或 `frida-gadget` 重打包注入而非 server 模式。判据:gadget 内嵌进程内,没有独立 server 进程和默认端口特征。
- 用 `spawn` + `gating`/`-f` 挂起再注入脚本再 resume,在检测代码执行前就 hook 掉检测函数。核心是抢在检测之前完成 hook。可 hook `pthread_create` 提前拦截检测线程的创建。
- 转向不注入的正交路径:改用中间人抓包(见 SSL pinning 条)从网络侧拿数据,或用静态插桩重打包(smali patch 掉检测)后再上 frida,或换 objection 的 patchapk。别在同一个注入维度死磕。

### 抓不到 HTTPS 流量(证书固定)
- 先确认是 pinning 而非代理没走。看报错:App 里网络失败但抓包工具无请求=流量没走代理或握手被拒。判据:hook `SSLContext`/`TrustManager`/`X509TrustManager.checkServerTrusted`,看是否有自定义实现抛异常。
- 分层试。OkHttp 用 `CertificatePinner`——hook 它的 `check` 方法直接返回。通用方案上 objection 的 `android sslpinning disable` 或成熟的 universal unpinning frida 脚本(覆盖 TrustManager、OkHttp、Conscrypt、WebView 多种)。判据:脚本加载后代理能看到明文请求。
- 转 native。Flutter/自研网络栈在 `libssl.so`/`boringssl` 里做 `ssl_verify`。hook `SSL_get_verify_result` 返回 0,或 hook `ssl_crypto_x509_session_verify_cert_chain`。Flutter 还不走系统代理,得用透明代理(iptables 重定向)+ hook `BoringSSL`。
- 这是正交问题——代理感知。App 可能硬编码不读系统代理(Flutter/某些 SDK)。转用 VPN 模式抓包(如 tun2socks/ProxyDroid)或 iptables `REDIRECT` 到透明代理端口,强制流量落到你的抓包器。
- 客户端也带证书。从 App 里 dump 出客户端证书和私钥(hook `KeyStore.load`/`PrivateKey`,或找 `.p12`/`.bks` 文件+口令),把它导入抓包工具做客户端认证。

### 找不到关键函数该 hook 哪里
- 从"可观测的锚点"反推。UI 有提示文字?搜字符串资源找到引用它的类。有网络请求?从请求参数名反查生成它的方法。判据:先锁定一个你能触发的行为,再顺着调用链找。
- 用运行时栈回溯。hook 一个必经的底层函数(如加密、`toString`、`StringBuilder`),打印 `Thread.currentThread().getStackTrace()`,从调用栈里看是哪个业务类调过来的。让运行时暴露调用关系。
- 用 `frida-trace` 或 objection 的 `android hooking search classes/methods` 按关键词撒网,配合触发操作看哪些方法在你点击时被调用。或 hook `ClassLoader.loadClass` 看动态加载了什么。也可以按方法签名特征(参数类型、返回类型)筛。
- 缩小时间窗口。在触发操作前一刻开始 trace,操作后立刻停,只看这段的调用。或用差分:做 A 操作记录一组调用,做 B 操作记录另一组,取差集。
- 转维度。可能是 DEX 动态加载/热修复/加壳,类根本不在原 APK 里。hook `DexClassLoader`/`InMemoryDexClassLoader` dump 运行时 DEX,或用脱壳工具(FRIDA-DEXDump)从内存捞出真实 DEX 再静态分析。

### 加固壳导致代码看不见
- 先识别壳厂商(360、腾讯乐固、爱加密、梆梆等有特征 so 名和目录)。判据:`lib/` 下的特征 so、`assets/` 里的加密 dex。不同壳脱法不同,但通用思路是内存 dump——壳最终要把真实 DEX 解密加载进内存。
- hook DEX 加载点。ART 上 hook `OpenMemory`/`DefineClass`/`DexFile` 相关,或用现成脱壳 frida 脚本(FRIDA-DEXDump)扫描进程内存里的 dex magic(`dex\n035`)整片 dump。判据:dump 出的 DEX 能用 jadx 打开看到真实逻辑。
- 二代壳把方法体运行时才回填(instruction 抽取)。需要主动调用触发每个方法回填,或 hook 解释器执行入口(`ExecuteSwitchImpl`/`artInterpreterToInterpreterBridge`)逐方法 dump CodeItem 再回填补全。这是更重的正交打法。
- 转策略——放弃还原代码,改做行为观测。既然静态还原不了,就在其调用系统 API 的边界 hook(crypto、网络、文件),从输入输出黑盒推断逻辑。红队目标通常是拿到数据/绕过校验,不一定非要看懂代码。

### hook 上了但方法有重载调不动
- 必须显式指定重载签名:`.overload('java.lang.String', 'int').implementation = ...`。判据:先用 `.overloads` 打印所有重载,或先 `.overload('...')` 不确定时用 `Java.enumerateMethods` 看完整签名。参数类型要写全限定名。
- 用 `.overloads.forEach` 把所有重载都 hook 上,每个打印自己的签名和参数,运行时看哪个被触发。定位后再精确 hook 目标那个。
- 在 overload 上下文调原实现要用 `this.methodName.overload(...).call(this, args)` 或直接 `this.methodName.apply(this, arguments)`,注意保持 this 绑定。返回值类型也要匹配,基本类型别返回 undefined。
- 内部类用 `$` 连接:`Outer$Inner`,匿名类是 `Outer$1`。用 `Java.enumerateLoadedClasses` 或 `enumerateMethods` 确认真实类名再 hook。

### 时机太早类还没加载
- 类是运行时才加载的。别在脚本顶层直接 `Java.use`,包在 `Java.perform` 里,并延迟到类加载后。判据:如果启动即报错说明类尚未由 ClassLoader 加载。
- hook `ClassLoader.loadClass`,当加载到目标类名时再执行你的 hook。或对动态加载的 DEX,用 `Java.enumerateClassLoaders` 找到承载目标类的那个 ClassLoader,用 `Java.classFactory.loader = 那个loader` 切换后再 `Java.use`。
- 默认 factory 只搜默认 loader。遍历所有 classloader 找到能 load 目标类的那个,创建对应的 `Java.ClassFactory` 实例来 use。这是插件化 App 的常见坑。
- 转被动观测——不主动找,而是 hook 目标方法所在类必经的父类/接口方法,或干脆 hook `DexFile.defineClass` 全量记录,让类加载事件自己冒出来。

### 参数/返回值改了不生效
- 先确认 hook 真的命中——在 implementation 里加日志。若没打印,hook 点错了(重载错、类错、根本没走这个方法)。若打印了但改值无效,可能校验结果被缓存或有二次校验。判据:日志是排查一切的起点。
- 可能改晚了——真正的判断用的是别的中间变量,或结果在 native 层已定。往上游 hook,或找真正消费这个值的地方。也可能有完整性自校验(见签名校验条)发现被 hook 后走了降级逻辑。
- 类型要严格匹配:`boolean` 返回 `true` 不是 `1`,`long` 别用 JS number(超 2^53 精度丢失)要用 `.valueOf` 或 Frida 的 Int64/UInt64。返回对象时构造要正确。
- 对象要通过其方法/字段修改,或构造新实例替换。改字段用 `obj._fieldName.value = ...`(私有字段加下划线或用反射)。数组、ByteArray 用 `Java.array` 处理。
- 转 native。Java 层这个方法可能只是转发,真正判断在 JNI。上 `Interceptor.attach` hook 对应 native 导出函数,改 native 返回值(`retval.replace()`)。

### 只能 hook 到边界看不到内部
- 转 native hook。先定位:`Module.getBaseAddress('libxxx.so')` + 函数偏移(导出函数用 `Module.findExportByName`,非导出用 IDA/Ghidra 算偏移)。`Interceptor.attach` 在 `onEnter`/`onLeave` 读寄存器和内存。
- `base.add(0xOFFSET)` 得到绝对地址再 attach。注意 Thumb 模式地址要 `|1`(arm32)。判据:offset 从静态分析(IDA)拿,base 从运行时拿,两者相加。PIE 下每次 base 变,必须运行时取。
- 用 `args[n]` 拿寄存器值,`Memory.read*` 读内存:`ptr.readCString()`、`readByteArray(len)`、`readPointer()`。结构体按偏移逐字段读。ARM64 参数在 x0-x7。想看数据流可 `hexdump(args[0])`。
- so 可能校验 `.text` 段 CRC 检测 inline hook。转用 `Stalker` 做指令级 trace(不改内存)、或先 hook 掉它的完整性校验函数、或用硬件断点(`Process.setExceptionHandler`)代替 inline patch。

### 加密参数逆不出算法
- 红队不必逆出算法,做 RPC 黑盒调用即可。用 frida 把 App 内的签名函数暴露成远程可调接口(`rpc.exports`),你传参数它返回签名。判据:能稳定输入 payload 得到正确 sign,就等于拥有了签名能力,无需理解算法。
- 保持 App 运行态做 RPC,让它带着真实上下文算。或先 hook 把这些依赖 dump 出来固化。判据:RPC 返回的 sign 拿去请求服务端能通过验证。
- 转规模化:多开 App 实例 + frida 池化,或把关键 so 抽出来用 unidbg 在纯模拟环境批量执行(脱离真机)。unidbg 适合可移植的纯计算 so。
- 补环境或退回真机 RPC。unidbg 需要补 JNI/syscall 环境,依赖重时成本高。判据:如果 so 大量依赖 Android framework,老实用真机 frida RPC 更快。

### 想主动调用一个内部函数
- 主动调用。静态方法直接 `Java.use('Cls').method(args)` 包在 `Java.perform` 里。实例方法需要一个实例。判据:静态且无副作用依赖的最好调。
- 两条路:`Java.choose('Cls', {onMatch})` 从堆里抓一个已存在的活实例来调(带真实状态);或 `Java.use('Cls').$new(...)` 自己 new 一个(需构造参数正确)。判据:依赖内部状态的选 choose,无状态的可 $new。
- 实例可能还没创建或已回收。先在 UI 触发让它产生,或 hook 构造函数把实例存到全局变量供后续用。native 侧对象则用 hook 缓存指针。
- 多半是 JNI/线程上下文问题。主动调用要在 `Java.perform` 且在正确线程。涉及 UI 的方法需 attach 到主线程(`Java.scheduleOnMainThread`)。参数类型不匹配也会崩,逐个核对签名。

### WebView / 混合 App 逻辑在 JS 里
- 换战场到 Web 层。开 WebView 远程调试:hook `WebView.setWebContentsDebuggingEnabled(true)` 强制开启,然后 Chrome `chrome://inspect` 连上去,直接下断点看 JS。判据:能在 devtools 看到页面 DOM 和脚本即成功。
- 强制 hook 打开开关(上面),并 hook 检测点。或 hook `WebView.loadUrl`/`evaluateJavascript` 看加载的 URL 和注入的脚本。JS 与原生桥接看 `addJavascriptInterface`——hook 它能看到暴露给 JS 的原生方法。
- hook `@JavascriptInterface` 注解的方法(JS 调原生的入口)和 `evaluateJavascript`/`WebMessage`(原生调 JS)。这两个方向覆盖了所有 hybrid 通信。
- 转前端逆向维度——devtools 里运行时 deobfuscate、下 XHR 断点抓请求生成、或直接在 console 里调它暴露的全局函数做 RPC。和纯 Web 逆向同法。

### Flutter App 常规 hook 全失效
- 认清 Flutter 特性:业务逻辑编译进 `libapp.so`(Dart AOT),不走系统 proxy,自带 BoringSSL 做 TLS。所以两条主线:抓包要透明代理 + hook BoringSSL,逻辑分析要啃 native so。判据:代理无流量但设备联网正常=Flutter 不读系统代理。
- iptables/tun 把流量透明重定向到抓包器,再 hook `libflutter.so` 里的 `ssl_verify_result`(用 reFlutter 或社区脚本定位偏移)禁用证书校验。reFlutter 工具可重打包让流量走代理并 dump。
- 用 Dart AOT 专用工具(如 reFlutter、Doldrums、blutter)解析 Dart snapshot,还原类名方法名结构。纯 IDA 看 Dart runtime 很痛苦,专用工具能恢复符号。
- 转黑盒——放弃还原,直接透明代理看网络行为,或 hook `libflutter` 的 HTTP 层函数 dump 明文请求。红队要数据不一定要还原全部代码。

### frida 加载脚本无响应/卡死
- 二分法。先注入空脚本或只 `console.log('ok')`,若正常说明环境通、是脚本逻辑问题;若空脚本也卡,是环境/注入问题。判据:空脚本能否输出。
- 常见死因:hook 了高频函数(如 `StringBuilder.toString`)导致 IO 风暴;implementation 里同步阻塞;死循环;主线程里做重活。缩小 hook 范围,去掉高频 hook,console.log 减量或异步。
- 可能没走这个代码路径、类名/重载错、或被内联优化。加日志确认 hook 是否 attach 成功(attach 时打印一次),再确认方法是否真被调用(换个必经方法验证 hook 机制本身没问题)。
- 竞态——spawn 注入时机和类加载竞争。改用挂起注入(`-f` + 脚本里延迟/等类加载)。或 frida-server 不稳,重启 server、换稳定版本。

### 数据在内存里明文但要精准抓取
- 两条路:已知数据特征(如固定前缀/长度)用 `Memory.scan` 扫内存匹配;不知具体值就 hook 数据必经的处理函数。判据:有明文样本或特征模式就直接 scan 定位地址,再下内存断点看谁访问它。
- 用 `MemoryAccessMonitor` 或硬件断点监控该地址的读写,触发时打印调用栈,定位到访问它的代码。这是"从数据反推代码"的打法。
- 抢时机——hook 清零函数(`memset`/Arrays.fill)前一刻抓,或 hook 它的生产者函数在生成瞬间 dump。别等它进内存再扫,直接在源头拦。
- 转到解密边界。既然内存里也是密文,说明解密发生在使用的最后一刻。hook crypto 解密函数,在 `onLeave` 抓解密后的明文输出。

### 反调试导致 attach 后进程被 kill
- 定位反调试机制。常见:`ptrace(PTRACE_TRACEME)` 自我保护、检测 `/proc/self/status` 的 TracerPid、定时检测 frida 特征线程。判据:TracerPid 非 0 触发退出。hook `ptrace` 让它返回成功但不真调用,hook `fopen("/proc/self/status")` 篡改 TracerPid 为 0。
- hook `pthread_create`,识别看门狗线程的入口函数,拦截其创建或让其函数体空转。或找到检测函数直接 `Interceptor.replace` 成空实现。
- 抢在 so 加载前 hook。hook `dlopen`/`android_dlopen_ext`,在目标 so 加载完成、`JNI_OnLoad` 执行前插入你的 hook。或 hook `linker` 的 `call_constructors`。时机是关键。
- 转不依赖 attach 的路径:静态 patch 掉反调试 smali/机器码后重打包,或用模拟器/unidbg 脱离真机反调试环境,或从网络侧 MITM 拿数据。换维度别硬刚。

### 想批量自动化操作 App(薅接口)
- 分两层:签名能力用 frida RPC 暴露(前面条已述),批量请求用外部脚本(Python)组织。App 只负责算签名,请求由脚本发。判据:脱离 UICI 用纯 HTTP + RPC 签名跑通一次。
- hook 指纹采集点(IMEI、Android ID、MAC、设备型号)统一伪造成一套,或多开多套指纹。风控维度要具体分析它采集什么,逐项可控。
- 这转到业务风控对抗维度:控制请求节奏拟人化、轮换 IP(代理池)、轮换设备指纹和 token。别用同一指纹高频打。
- 单 App 实例非线程安全易串号。改多实例隔离(每实例一套上下文),或串行化 RPC 调用加锁。或抽 so 用 unidbg 无状态并发算签名。

### 抓包看到加密 body 但要改包重放
- 不在网络层改,在加密前改。hook 加密函数的 `onEnter` 拿到明文 payload,在这里篡改参数,让 App 用你改后的明文重新加密发出。判据:抓到的密文变了且服务端接受=改包成功。
- hook 解密函数的 `onLeave`,拿到解密后的明文响应,篡改后返回给业务逻辑。这是客户端侧越权测试的常用点。但注意这只影响本地展示,真越权要看服务端。
- 用 RPC 实时重新签名而非重放旧包。每次请求现算 sign+时间戳。防重放机制要求你拥有签名能力(见 RPC 条),而不是简单重放。
- HMAC 也在客户端算,hook 它的输入用改后的 body,让它算出匹配的新 HMAC。只要密钥/算法在客户端,所有校验都能顺着重算。

### 签名/完整性校验发现被篡改
- 定位校验点:App 校验自身签名(`PackageManager.getPackageInfo` 拿 signatures 比对哈希)。hook `getPackageInfo`/`GET_SIGNATURES` 返回原版签名信息。判据:hook 后不再报篡改。
- 转 native。so 里 `fopen` APK 自己算 CRC/hash 比对。hook 文件读取返回原始内容,或 hook 比对函数返回相等。或者干脆不重打包,改用 frida 运行时 patch(不改文件就不触发文件完整性校验)。
- 这是服务端侧校验,本地 hook 治标不治本。转向:用能过 attestation 的环境(硬件级难绕)、或攻击验证逻辑本身(服务端如何用这个 attestation 结果)、或接受降级功能。硬件证明是正交的强防御。
- 优先选不触发校验的路径:纯 frida 运行时注入而非重打包,从根上避开文件完整性和签名校验。能不改文件就不改文件是绕过一切静态完整性校验的上策。

### iOS 越狱环境下的 hook 差异
- iOS 逻辑主要在 Objective-C/Swift 的 Mach-O 里。先解密(App Store 包是加密的):用 frida-ios-dump/dumpdecrypted 脱壳拿到明文可执行文件。判据:class-dump 能列出类和方法说明脱壳成功。
- frida 的 `ObjC.classes['ClassName']['- methodName:'].implementation` hook,或用 `ObjC.chooseSync` 抓实例。OC 运行时可反射,比 Android 更易 hook。用 `frida-trace -m '-[Class method]'` 撒网。
- 纯 Swift 无 OC 桥接的方法要按符号/偏移做 native hook(`Interceptor.attach` + `Module.findExportByName`)。或 hook 它调用的 OC/Foundation 边界。Swift 名字 mangled,用 demangler 还原。
- 同 Android 思路但工具不同:越狱检测 hook `fork`/`stat`(查 /Applications/Cydia.app)/`dyld` 查注入库;pinning 用 SSL Kill Switch 或 frida unpinning。检测原理相通,只是 API 换成 iOS 的。
- 转重签名注入:用 frida-gadget 重签名打包(需开发者证书),或用 objection patchipa。无越狱下用 gadget 内嵌方式,牺牲便利换可行性。

### hook 位置对但被内联/优化掉了
- native 小函数常被 inline,调用点直接展开,没有独立函数入口可 attach。判据:IDA 里看不到对该函数的 call、或函数很小。应对:hook 它的调用者(caller)在展开处理的位置,或用 Stalker 指令级 trace 找到对应指令段。
- frida Java hook 依赖解释器/JIT 入口,AOT 方法可能绕过。用 `frida --runtime` 相关设置,或强制反优化。objection/frida 新版对 AOT 有处理。也可 hook 更上层未被优化的入口。
- 用 Stalker 对整个模块/线程做指令跟踪,定位目标代码段执行,在指令级别观测寄存器变化。Stalker 不需要函数边界,适合被内联/混淆到没有清晰入口的代码。
- 限定范围——只 follow 特定线程、只在触发操作的时间窗内跟踪、用 `Stalker.exclude` 排除无关模块。或先粗定位模块再局部精跟。

### 多进程 App 注入错了进程
- 先枚举进程:`frida-ps -Ua` 看该 App 的所有进程。判据:目标功能所在进程可能不是主进程(推送、支付常独立进程)。找到承载目标类的进程再 attach。
- 用 frida 的 child gating(`enable_child_gating`)在 fork/spawn 子进程时暂停并注入。或 hook `Process.fork`/`Runtime.exec` 捕获子进程创建。这样能抓到刚诞生的子进程。
- 每个进程都注一个探针脚本(`Java.enumerateLoadedClasses` grep 目标类名),哪个进程能枚举到目标类,逻辑就在那。用进程列表逐个排查。
- 转 IPC 维度——hook Binder 事务(`transact`/`onTransact`)看跨进程传的数据,或 hook `Messenger`/`ContentProvider` 边界。逻辑可能分散在多进程协作里,抓 IPC 数据流最直接。

### 时间/环境依赖导致行为不可复现
- hook 环境采集点统一伪造。时间依赖 hook `System.currentTimeMillis`/`Date`;地区 hook `Locale`/`TelephonyManager` 的国家码;版本判断 hook 版本读取函数。把环境变量变成你可控的常量。
- hook 配置解析处,把服务端返回的开关字段改成想要的值。找到读取该 flag 的方法,在返回时篡改。这样本地强开被灰度的功能。
- hook 分组判定逻辑或分组 ID 生成(常基于设备 ID hash),伪造成目标组的值。或直接 hook "是否在实验组"的判断函数返回 true。
- 转服务端视角——客户端改不动就直接构造带目标参数的请求打服务端接口,绕过客户端灰度。灰度往往只是客户端展示控制,接口本身可直连。

### frida 检测 App 用了双进程守护互拉
- 先识别守护机制:双进程互相监听、`JobScheduler`/`AlarmManager` 定时拉活、native `fork` 守护。判据:进程被杀立即重生。应对:同时冻结/注入两个进程,或先 hook 拉活逻辑禁用它。
- 用 child gating 同时接管父子进程,统一注入去检测脚本。两个进程当一个整体处理,别只顾一个。
- 先 hook 守护/拉活的触发点(`AlarmManager.set`、`startService`、native fork)让守护失效,断掉重生链,再从容分析主进程。先拆守护再分析。
- 转环境隔离——在受控模拟器里断网/冻结特定组件,或用 Xposed/LSPosed 模块级别接管,从框架层压制拉活行为,而非在进程里对抗。

### 抓到的数据要判断是客户端还是服务端漏洞
- 关键判据:改客户端后功能是否真生效且服务端认账。本地 hook 让 UI 解锁但请求受限数据服务端仍拒=纯客户端展示绕过,价值低。若服务端也放行=真越权,价值高。必须发实际请求验证服务端态度。
- 做对照实验:hook 解锁后触发受限操作,抓包看服务端响应。服务端返回真实受限数据=服务端信任了客户端(漏洞);服务端返回拒绝=只是本地绕过。永远以服务端响应为准。
- 转服务端越权测试——这说明服务端把授权判断下放给了客户端,是经典的客户端信任漏洞。直接构造请求改这个字段,批量测试各接口的服务端鉴权是否都这么松。
- 从这个信任缺陷横向枚举:客户端还传了哪些"本该服务端判断"的字段(价格、用户 ID、权限位)?逐个测服务端是否校验。客户端逆向的价值在于暴露服务端接口和参数,供服务端侧深挖。

### 密钥硬编码但取不到明文
- 别静态逆拼接逻辑,动态在使用点抓。hook `SecretKeySpec` 构造函数、`Cipher.init`,密钥作为参数传入时直接 dump 出来。判据:hook 到 key 的字节数组即拿到明文密钥。
- 转 native。hook native crypto 库(`libcrypto`/自研)的 key 设置函数(如 `AES_set_encrypt_key`、`EVP_EncryptInit`),从参数读 key。或在加密函数入口 dump 密钥缓冲区。
- 白盒把 key 融进查找表,没有可提取的 key。转黑盒——放弃提取 key,直接 RPC 调用它的加解密函数当预言机用。有加解密能力就够了,不必拥有 key。
- TEE 里的 key 导不出来。同样转 RPC/预言机思路——让 App 用 keystore 里的 key 帮你加解密。或分析业务是否真依赖这个 key 的机密性,攻其使用逻辑而非 key 本身。

### 逆向发现自定义协议(非 HTTP)
- 从 socket 边界 hook。hook `SocketOutputStream.write`/`InputStream.read`(Java)或 `send`/`recv`(native),dump 收发的原始字节。判据:拿到明文字节流后分析协议结构(长度头、类型、payload)。
- 往上游 hook——在序列化/加密之前的业务对象层抓。hook protobuf 的 `toByteArray` 前的对象,或加密前的明文。socket 层是最外层,真正可读的数据在业务层。
- 用 RPC 保持 App 内活连接,借它的连接发你构造的包。或还原协议后用脚本实现完整握手。自定义协议往往用 RPC 借道最省事。
- 转差分分析——固定其他条件,只改一个操作,对比字节流差异,逐字段推断含义。配合 hook 序列化点看字段名到字节的映射。黑盒差分比硬逆协议格式快。

### 该用 frida 还是 Xposed/LSPosed
- 判据看场景。快速迭代调试、native hook、临时探索选 frida(改脚本即时生效、无需重启)。需要持久化、开机自启、框架级稳定接管、长期挂着选 Xposed/LSPosed。红队侦察阶段 frida,固化利用/长期驻留用 Xposed。
- 转 LSPosed(基于 Zygisk,进程内 hook,无独立 server/端口特征)相对隐蔽,或 Xposed 模块。或魔改 frida 去特征。选型本身就是一种反检测转向。
- 转静态插桩——直接改 smali/dex 重打包实现 hook 效果,运行时无任何注入框架特征。牺牲灵活性换零运行时特征。或用 VirtualApp/沙箱容器加载目标 App 在受控环境 hook。
- frida-gadget 以库形式重打包进 App,无独立进程;或用定制 hook 框架。根据检测强度在"灵活-隐蔽"轴上选点,没有万能解,按对抗烈度调整。

### App 关键操作要人机验证/滑块
- 先分析验证码怎么集成:是 SDK(极验/腾讯防水墙类)还是自研。判据看请求里的验证 token 从哪来。若是标准 SDK,尝试 hook 其结果回调直接返回"验证通过",看服务端是否只认这个 token。
- 说明验证是服务端强绑定的,本地 hook 无效。转向:分析验证 SDK 的请求生成能否 RPC 复用(让 App 真过一次验证拿 token),或降低自动化对该操作的依赖。
- 转攻击面——绕过需要验证的那个接口,找不需要验证的同功能接口(有时其他端/旧版本 API 无验证)。或验证只在关键操作,把自动化目标改到无需验证的环节。
- 那不必绕过,手动过验证后用 frida 观测后续逻辑即可。区分目标:分析用手动过码+hook观测;批量才需要绕验证。别把分析问题当成对抗问题。

### 版本更新后偏移全失效
- 用动态特征定位替代硬编码偏移。用字节码模式(pattern)`Memory.scan` 搜函数特征、或按导出符号、或按字符串引用交叉定位函数入口。判据:换版本后无需改脚本仍能定位=特征匹配成功。
- 用相对定位——从一个稳定锚点(常量字符串、系统调用、稳定导出函数)出发,按调用关系或相对偏移推导目标。锚点越稳定,脚本越抗更新。
- 尽量上移到有符号/有稳定 API 的层。Java 层方法名比 native 偏移稳定;系统 API(libc、JNI)比业务 so 稳定。在稳定层 hook 能扛住业务更新。
- 转自动化定位——写脚本从静态分析(IDA/Ghidra 脚本按特征找函数)自动产出偏移喂给 frida,把"每次手算"变成"每次自动算"。工程化对抗版本迭代。

### 只有线上环境不敢乱测
- 先做只读观测再动手。第一阶段纯 hook 观测(读参数、看逻辑)不发异常请求,建立理解。判据:观测阶段不产生任何异常流量,零风险摸清机制。
- 用测试账号、小额、可回滚的操作先验证,别拿主账号打高危操作。控制影响面:先证明漏洞存在(单次小样本),再评估是否扩大。红队也要控制附带损害。
- 拟人化+低频+隔离环境。用独立设备/账号、模拟正常使用节奏、避免机器特征暴露。风控对抗是伴随始终的约束,不是最后才考虑。
- 转离线/镜像环境——脱出关键 so 用 unidbg 离线跑、或搭本地 mock 服务端复现协议、或申请测试环境。把破坏性验证移到不影响生产的沙盒里。

### 分析陷入僵局该怎么系统性转向
- 回到"逻辑在哪一层"的坐标系检查:Java 层 → native so → Dart/Unity/JS → 服务端。当前卡在哪层就往相邻层找。判据:如果 Java 边界看到数据进 native 就出不来,答案在 native;如果 native 也是转发,答案在服务端。逐层排除。
- 换观测维度:从"改代码逻辑"转"观测数据流"(hook crypto/socket/文件 IO 三大边界),从"静态还原"转"动态黑盒 RPC",从"客户端"转"服务端接口直连"。三组正交维度总有一个能突破。
- 重新审视目标本质。要的是数据?→ 抓数据边界不必懂代码。要的是绕过校验?→ 找校验点不必懂算法。要签名能力?→ RPC 不必逆算法。很多僵局源于把"红队目标"错当成"完整逆向目标"。
- 评估这条路的边际收益。若目标能从其他攻击面(Web端、小程序、开放 API、旧版本 App)更省力达到,就转攻击面。客户端逆向是手段不是目的,哪条路到目标最短走哪条。
- 回到侦察——重新做一遍信息收集,常有第一遍遗漏的线索(未分析的 so、隐藏 Activity、调试接口、注释里的测试地址、其他端点)。卡死时,补侦察往往比在原地加 hook 更有效。

## 客户端本地存储与硬编码利用

### 拿到一个 APK/IPA,先分流侦察路线
- 先做"零成本静态分流",别急着上 Frida。判据是投入产出比:①先看包体积和框架类型(原生 Java/Kotlin、Flutter、React Native、Unity、Cordova/Ionic、Electron)——框架决定后续工具链完全不同;②`strings`/`grep` 扫一遍看有没有裸奔的 http(s) 端点、AK/SK 前缀、`-----BEGIN`、`token=`、`Authorization`;③看 manifest/Info.plist 找导出组件、URL scheme、网络安全配置。三分钟内就能判断这是"密钥直接躺在 assets 里"的软目标,还是"加固+pinning+反调试"的硬目标。
- 不。先确认包是否被加固/加壳(见脱壳链)。静态没结果有两种可能:真没有,或者被壳藏起来了。先用 `apktool`/`jadx` 反编译看 Application 入口是不是 SDK 壳的代理类(类名像 `com.*.StubApp`、`ProxyApplication`),DEX 数量异常少、方法体是 native。确认加固后再决定脱壳 vs 直接动态,而不是盲目上 Frida 浪费时间。
- 这是最常见的"看起来卡死"点。Flutter 逻辑在 `libapp.so`(AOT 快照,需 blutter/reFlutter),Unity 在 `libil2cpp.so`+`global-metadata.dat`(用 Il2CppDumper 恢复符号)。转向维度:从"读 Java 层"切到"读 native 层符号恢复",或者干脆放弃逆向逻辑,转到网络层观测行为(它的密钥最终还是要发出去)。
- 转"运行时/网络边界"维度。客户端再怎么藏,密钥在使用瞬间必然明文出现在内存和网络请求里。放弃硬啃字节码,改为:①插桩抓运行时内存;②抓包看它实际发什么(即使 pinning 也可绕);③抓它落地的本地文件(运行后 SharedPreferences/沙盒里往往缓存明文)。
- 软目标优先静态 grep(可能 30 秒出货);硬目标优先"运行后抓落地文件+抓包",因为动态观测比逆向脱壳快。逆向脱壳是最后手段——它信息最全但最耗时。
- 若目标是拿服务端权限,则客户端只是入口。当客户端已经交出可用的服务端凭证/端点/加密协议时立刻转服务端;当客户端啥都没有且加固极硬,评估是否有更划算的入口(Web、API 网关),别在一个加壳 App 上耗到底。

### 反编译工具链选型与失败回退
- 按目的选。看 Java 层逻辑/搜字符串用 `jadx`(反编译到 Java,可读性最好);要改资源、看 smali、重打包用 `apktool`;native `.so` 分析用 `ghidra`/`IDA`。iOS 则是 `class-dump`/`Hopper`/`ghidra` + 砸壳(frida-ios-dump)。默认起手 jadx-gui,全局搜索最快。
- 别卡在单一工具。降级到 smali(`apktool d`)读原始字节码——反编译失败但 smali 一定在。或换 CFR/Procyon 等其他反编译器交叉验证。关键逻辑用 smali 逐指令读,虽然慢但不会漏。
- 密钥类:`secret`、`password`、`passwd`、`pwd`、`key`、`token`、`apikey`、`appkey`、`appsecret`、`aes`、`des`、`iv`、`salt`、`sign`。云厂商前缀:`AKIA`(AWS)、`LTAI`(阿里云)、`AKID`(腾讯云)。端点类:`http://`、`https://`、`.com/api`、`internal`、`test`、`dev`、`staging`。凭证格式:Base64 长串、`eyJ`(JWT 头)、`-----BEGIN`。
- 加约束缩小信噪比:①正则匹配固定长度的十六进制/Base64(如 32/16 位对齐的 AES key);②看赋值上下文是否 `static final`(硬编码常量);③过滤第三方库路径(`okhttp`、`gson`、`androidx`)只看应用自身包名;④优先看"和加密函数/网络函数在同一类"的常量。
- 转"动态插桩替代静态阅读"。不理解算法没关系,直接 hook 加密函数入口打印明文入参、hook 网络函数打印明文请求体。逆向的目的是拿到密钥/协议,动态能直接给结果,绕开读代码的智力成本。

### 硬编码密钥搜索:哪些藏身之处最容易漏
- 不能下这个结论。硬编码有很多非代码藏身处,常被漏掉:`assets/` 下的 config.json/*.properties/*.xml/证书文件、`res/raw/`、`res/values/strings.xml`(常有 `google_api_key`、`facebook_app_id`)、`AndroidManifest.xml` 的 `<meta-data>`、`resources.arsc`、Native `.so` 的 `.rodata` 段、甚至图片/字体的尾部隐写。逐个覆盖。
- 第三方 SDK 的公开-但敏感凭证:地图 key、推送 appkey、统计 SDK secret、`google_maps_key`、Firebase 配置(`google-services.json` 常直接打进 assets,里面有 project id、api key、database url)。这些能横向进第三方云后端。
- 这是常态。看代码里"对某常量做变换后传给加密函数"的模式——常量本身是密文。手段:①把编码常量抠出来在本地复现解码逻辑;②或不解码,直接动态 hook 变换函数的返回值。判据:只要变换是纯客户端可复现的,密钥就等于公开。
- 先 `strings libxxx.so` 扫 `.rodata`;找不到就 ghidra 定位 JNI 导出函数(`Java_com_xxx`),回溯它引用的常量数据。native 常把 key 拆成字节数组分散初始化(反 strings),这时静态很痛苦——转动态 hook 该 JNI 函数返回值更快。
- 转"密钥不在包里,而在运行时下发/派生"的假设。可能是:首次启动从服务端拉取(抓包看初始化请求)、由设备指纹派生(hook 派生函数)、存在远程配置里。此时正交转向是抓"密钥获取的那次网络交互"或"派生密钥的那个函数",而不是继续在包体里翻。
- 会。转"版本历史对比"维度:从第三方 APK 站/应用市场缓存拉多个历史版本,diff strings 和 config——开发常在某版本"修复"了硬编码(删了明文)但旧版仍可下载,老 key 若服务端没轮换仍有效。

### 加固脱壳的决策与时机
- 先问脱壳的必要性。如果你的目标(端点、密钥、协议)动态 hook 就能拿到,别脱壳——脱壳成本高、易失败。脱壳只在"必须通读完整业务逻辑/找隐藏分支/静态审计"时才值得。判据:目标是"点状拿密钥"就动态,是"面状审代码"才脱壳。
- 优先"运行时内存 dump"类通用脱壳,不针对特定壳版本:Frida-DEXDump 一类工具,在 App 运行到主界面后从内存扒出解密后的 DEX。这比逆向壳的解密算法快一个数量级。落地后再 baksmali 恢复。
- 这是抽取壳(方法级抽取)的特征——DEX 结构在但方法体是运行时填充。转向:用"主动调用"或指令级 dump(如 fart、youpk 这类基于 ART 主动调用+日志的方案),遍历触发所有方法完成填充后再 dump。或者接受"只 dump 到关键类"够用即止。
- 先解决检测再脱壳(见反调试绕过链)。转向选择:用非注入式方案(基于 ART hook 的 LSPosed 环境,或修改 ROM/模拟器)、或用 unidbg 纯模拟执行局部逻辑而不真跑 App。
- 彻底放弃"拿到完整代码"的执念,转"黑盒行为观测"。你要的不是代码,是它的对外行为:抓包看协议、hook 单点函数拿密钥、观察它读写的本地文件。加固保护的是代码可读性,保护不了它运行时的实际行为——从可读性维度转到行为维度。

### SSL Pinning 绕过的分层决策
- 先区分是系统不信任用户 CA(Android 7+ 默认)还是应用层 pinning。判据:装了系统级 CA(或 magisk 模块信任用户 CA)后能抓,就只是信任问题;装了还抓不到,才是应用层 pinning。别一上来就假设 pinning,先排除 networkSecurityConfig 的信任配置。
- 成本从低到高:①先上通用 Frida 脚本(frida-multiple-unpinning/objection `android sslpinning disable`)——覆盖 OkHttp、TrustManager、原生 SSLContext 等主流实现,一键成功率高;②不行再看具体 pinning 实现(是 OkHttp CertificatePinner、还是自实现 X509TrustManager、还是 native BoringSSL)针对性 hook。
- Flutter 不走系统代理且 pinning 在 BoringSSL,通用 Java hook 无效。转向:①hook native `ssl_verify`/`SSL_CTX_set_custom_verify`(reFlutter 或 patch libflutter.so);②或用 iptables/proxy 强制流量转发 + 修改 so 里的校验返回。这是从"Java 层 hook"正交转到"native 层 patch"。
- 从包里找客户端证书:`.p12`/`.pfx`/`.bks` 常硬编码在 assets,密码常硬编码在代码里。提取出来导入抓包工具做客户端证书,即可完成双向握手。这把"pinning 绕过"问题转成了"硬编码证书提取"问题。
- 放弃"在网络链路上解密",转"在应用内部取明文"。流量加密前后必然在内存/函数入参里是明文:hook 加密函数(如 `doFinal`、`SSL_write`)拿加密前的明文请求体,或直接 hook 业务层网络封装函数(`Retrofit`/`OkHttp` 的 Request 构造)。这样根本不碰 TLS 层,pinning 再强也拦不住。

### Root/越狱检测导致 App 拒启动
- 先判定是 root 检测还是别的(签名/完整性)。root 检测常查:`su` 二进制路径、`Superuser.apk`、`test-keys`、`ro.debuggable`、magisk 特征、`/system` 可写。先抓 logcat 看退出前日志,或 hook `System.exit`/`Process.killProcess` 回溯调用栈定位检测点。
- 优先环境侧隐藏,而非逐个 hook:Magisk Hide/Zygisk + Shamiko/DenyList 隐藏 root,LSPosed 的 HideMyApplist 隐藏可疑包。环境层解决一次能过很多 App。判据:通用隐藏能过就别写针对性 hook。
- 转函数级 hook:objection `android root disable` 或 Frida hook 具体检测方法让其返回"未 root"。若检测在 native,hook `fopen`/`access`/`stat` 对敏感路径的调用返回失败。逐点消除。
- 转"无 root 动态分析"维度:①用 frida-gadget 重打包注入(不需要 root 的设备,把 gadget 打进 App);②或用 unidbg 模拟执行目标 .so 中的算法(根本不启动完整 App);③或换真机非 root + 免 root 容器框架。绕过检测的正交解是"不给它可检测的 root 环境"。
- 回退到纯静态+局部模拟。用 unidbg/qiling 把关键算法函数单独抠出来在 x86 上跑,喂输入拿输出,完全不依赖真实运行环境。这是从"整机动态"降维到"函数级仿真"。

### Frida hook 的目标函数选择
- 不要盲 hook。先缩小范围:①静态 jadx 里找加密/签名相关类,定位 `doFinal`、`getSignature`、`sign`、`encrypt`;②或用 objection/frida-trace 通配符批量 trace(`javax.crypto.Cipher.*`、`java.security.*`)先观测哪些被调用;③从网络请求特征(某个加密 header)反推构造它的函数。
- hook 加解密的收口点:`javax.crypto.Cipher` 的 `init`(拿 key/iv)和 `doFinal`(拿明文/密文对),`Mac`(HMAC 签名),`MessageDigest`。一把 hook 住 `Cipher.init` 就能截获所有 AES/DES 的 key 和 iv,不用管业务在哪调的。
- 加过滤条件:按调用栈(打印 `Thread.currentThread().getStackTrace()`)只留业务包名触发的;按参数特征(密文长度/明文含目标关键词)过滤;或在触发目标操作(如点登录)前后打时间戳窗口内的调用。
- 转 native hook:`Interceptor.attach` 到导出符号(`Module.getExportByName`),或对未导出函数用基址+偏移 hook。常 hook 的 native 收口:`SSL_write`/`SSL_read`(拿 TLS 明文)、`memcpy`/`strcpy`(拿拷贝中的密钥)。
- 见反调试链——先过检测。若实在过不了,正交转向"离线仿真":unidbg 加载目标 .so,自己实现 JNI 环境调用目标函数,在没有反 Frida 干扰的纯净环境里拿结果。反 Frida 保护的是"在真机注入",保护不了"函数被搬到别处执行"。

### SharedPreferences / plist / 沙盒文件提取
- 按"明文概率"排序翻沙盒:Android `/data/data/<pkg>/shared_prefs/*.xml`(登录 token、用户信息常明文)、`/databases/*.db`、`files/`、`cache/`;iOS `Library/Preferences/*.plist`、`Documents/`、`Library/Caches/`。开发图省事常把 token/密码/用户资料明文塞 SharedPreferences。
- 加密说明有 key,而 key 大概率也在客户端。转"找解密 key":可能硬编码、可能在 Keystore、可能设备派生。判据:若用了 `EncryptedSharedPreferences`,key 在 AndroidKeystore(见 Keystore 链);若自研加密,key 常硬编码——hook 它的解密函数直接拿明文,比找 key 更快。
- 转免 root 提取:①`adb backup`(若 App allowBackup=true,见备份链);②debuggable 的 App 用 `run-as <pkg>` 访问私有目录;③iOS 用备份提取或已越狱设备。或者干脆重打包设 debuggable/allowBackup 再装。
- 用行为触发定位:清空沙盒→执行目标操作(登录/支付)→diff 沙盒变化,新增/改动的文件就是目标。或 hook 文件写入(`FileOutputStream`、`SharedPreferences.Editor.putString`)打印键值和路径。
- 转"运行时内存"维度。数据在展示/使用时必然解密进内存:hook 读取函数拿解密后的返回值,或直接 dump 进程内存搜明文。本地文件加密防不住"App 自己解密来用"的那一刻——在使用点拦截。

### Keystore / Keychain 内数据的取用
- 通常不能直接导出(硬件级 key 不出 TEE/SE)。但这不代表拿不到数据。改变思路:你要的不是 key 本身,是"用 key 解密后的明文"。App 有权限用这个 key,你 hook App 让它替你解密即可。
- hook Keystore 相关调用:Android hook `Cipher.doFinal`(此时 key 已从 Keystore 加载,你拿明文输出)或 hook `KeyStore.getKey` 后的使用点;iOS hook `SecItemCopyMatching`(直接返回 Keychain 里的条目)。判据:只要 App 在运行且已解锁,它的解密能力就是你的。
- 越狱设备用 keychain-dumper,或 objection `ios keychain dump`。注意 `kSecAttrAccessible` 属性决定可访问性(锁屏态、本设备限定等)。这直接给出所有 App 存的凭证。
- 转向绕过认证门:hook 生物识别回调(`BiometricPrompt` 的 `onAuthenticationSucceeded`)直接触发成功路径,或 hook 认证校验函数返回 true。让"认证通过"的分支无条件走,后续解密就正常执行。
- 放弃客户端侧,转服务端信任边界。Keystore 保护的是"这台设备本地的数据",但 App 用它解密后终究要和服务端交互——转去抓解密后发往服务端的明文,或直接攻击服务端 API(客户端加密再强,服务端逻辑漏洞与它无关)。

### 硬编码云凭证(AK/SK)落地利用
- 先验活再谈利用。别直接猜权限,用官方 CLI/SDK 最小动作探活:如查询当前身份、列举资源。判据:能返回身份信息说明凭证有效,返回的账号/ARN 还告诉你这是子账号还是主账号、大概什么服务。
- 枚举权限而非乱试:先试只读+列举类动作(list buckets、describe instances)划定服务边界,再逐服务探权限。工具化用对应云厂商的权限枚举脚本。原则:先普查权限地图,再定向利用高价值资源(对象存储、云主机、密钥管理、数据库)。
- 从窄权限找提权/横向线索:①这个 bucket 里可能有其他配置文件/更高权限凭证;②检查是否能 `iam` 相关动作(PassRole、AttachPolicy)做提权;③对象存储里的对象可能含服务端源码、备份、其他系统凭证。窄权限是跳板不是终点。
- 转其他凭证源,别在死凭证上耗:①同包里的其他 SDK 凭证(推送/短信/存储各一套);②STS 临时凭证获取接口(客户端常有换 STS 的逻辑,hook 它拿新鲜临时凭证);③服务端下发凭证的接口(抓包)。正交转向"凭证的活水源头"而非纠结一潭死水。
- 能。对象存储常是横向枢纽:找里面的 `.env`/config/备份/日志→挖更多凭证;若 bucket 挂载为网站源→可能可写入 webshell;若被内部系统当可信数据源→投毒。把"存储访问"升级为"代码执行/凭证扩散"。

### 硬编码 token/JWT 的权限探测与重放
- 先解析再重放。JWT 直接 base64 解 header/payload 看:签发者、过期时间(`exp`,长期或永不过期最危险)、权限 scope、角色 claim、用户/租户标识。API key 则看它在哪个请求头用、配哪个端点。判据:payload 里的角色/scope 直接告诉你权限上限。
- 拿抓包看到的 API 结构做横向探测:带着 token 遍历已知端点,观察 401/403(无权)vs 200(有权)。重点试:管理类端点、其他用户资源(改 ID 做越权)、内部/调试端点。token 的真实权限=服务端实际放行的集合,靠探测得出。
- 试经典 JWT 弱点:①`alg:none` 是否被接受;②签名密钥是否弱/硬编码在客户端(若客户端能签发,你就能伪造任意 claim);③RS256→HS256 混淆(用公钥当 HMAC 密钥)。判据:客户端存在签发/校验逻辑时,密钥大概率也在客户端可得。
- 转"获取新 token 的流程":抓登录/刷新接口看它怎么换 token。若硬编码的是"能换取用户 token 的上游凭证"(如 client_secret、refresh_token),价值远高于单个过期 access_token——用它走 OAuth 流程换新鲜 token。正交转向"发证机制"而非"某张过期证"。
- 转"越权/横向"维度:token 身份不变,但服务端可能存在 IDOR、越权接口、多租户隔离缺陷。用这个合法低权 token 做认证,去打服务端授权逻辑漏洞——客户端给的是"入场券",服务端授权缺陷才是"提权门"。

### 重打包/完整性校验绕过
- 先小成本试探:apktool 解包→随便改点无关资源→重签名安装→跑。若正常运行,大概率没签名自校验;若闪退/提示"非官方版本",则有完整性校验(签名比对/DEX CRC/文件哈希)。先摸清有没有校验再决定要不要精细绕过。
- 常见校验点:`PackageManager.getPackageInfo` 取自身签名比对硬编码值、校验 APK 文件 CRC、校验 classes.dex 哈希。绕法:hook `getPackageInfo`/`getPackageSignatures` 返回原始签名;或找到校验函数直接 patch 成永远通过。静态改比运行时 hook 更稳(改完就干净)。
- 转向"不重打包"路线。既然改包会触发校验,那就不改包:用免 root 注入以外的方式,如 LSPosed 模块(hook 不改 APK 文件)、或 Frida 直接 attach 运行中进程。校验的是"文件被改",你不改文件它就无从检测。
- 不需要。反问自己目的:若目的是动态分析,用 attach 式 Frida/LSPosed 完全不碰 APK 文件,直接绕开整个完整性校验话题。只有"需要分发改后版本给受害者"或"必须持久化注入"才非重打包不可。
- 转"在校验之前劫持"或"服务端侧下手":①用免 root 容器免修改原包运行并注入;②若校验依赖服务端下发的期望哈希,攻击那个下发通道;③或分析校验是否有 TOCTOU 窗口。正交转向:从"骗过本地校验"转到"控制校验所依赖的外部输入"。

### 客户端本地鉴权/业务校验绕过
- 先确认判断到底在哪端。判据:断网/改本地数据后功能状态是否变化。若本地改 `isVip=true`(改 SharedPreferences 或 hook getter)就生效,说明是客户端鉴权——这是设计缺陷,直接绕。若本地改无效、每次都问服务端,则本地绕不了。
- 三条:①改本地存储的标志位;②hook 返回判断结果的函数让它恒真(`isVip()`→true、`checkLicense()`→pass);③patch smali 里的条件跳转(把 if-eqz 逻辑反转/删除)。选哪个看要一次性验证(hook)还是持久化(patch 重打包)。
- 有。转"篡改服务端响应"维度:服务端返回 `{vip:false}` 但由客户端解析生效——用抓包工具改响应包为 `{vip:true}`,或 hook 解析函数。判据:只要"最终决策在客户端做",服务端说什么都能被中间人改写。
- 做对照实验:本地全绕(标志位+hook+改响应)后,让功能真正产生服务端副作用(如真下单、真解锁远程设备)。若只是界面显示变了但服务端不认账(下单失败/设备不动),说明真正的 gate 在服务端,本地绕过是"自欺"。及时止损别在假胜利上浪费时间。
- 转服务端授权攻击面:抓客户端与服务端交互的鉴权请求,去打服务端的越权(IDOR)、参数篡改、支付/订单逻辑漏洞、竞态。客户端只是 UI,真正的权限决策在服务端——把战场从设备转到 API。

### WebView / 混合应用的本地攻击面
- WebView 引入 web 侧本地存储:`/data/data/<pkg>/app_webview/` 下的 Cookies、Local Storage、IndexedDB(SQLite 文件,常存 session/token 明文)。此外看 JS Bridge(`addJavascriptInterface` 注册的原生接口)——它常暴露读文件、取设备信息、调原生功能,是 web→native 的桥。
- 逆向找注册的接口名和方法(jadx 搜 `addJavascriptInterface`、`@JavascriptInterface`)。若 WebView 加载的 URL 可控(明文 http、可中间人、或有 XSS),就能从 web 侧调用桥方法读本地文件/拿 token。判据:桥方法权限×加载内容可控性=攻击价值。
- 转"本地 web 存储直取":不通过桥,直接扒 app_webview 目录下的 Local Storage/Cookies 文件,里面的 session token 往往能直接重放到 web 端。或看 WebView 是否 `setAllowFileAccess`/`setAllowUniversalAccessFromFileURLs` 开了导致 file:// 越权读本地文件。
- 那整个业务逻辑在 `assets/www/` 下的 JS 里,几乎裸奔:直接读 JS 源码找硬编码密钥、API 端点、鉴权逻辑——比逆向 Java 简单得多。转向"当作前端源码审计"来做。
- 回到 native 主体:Hybrid 只是外壳,核心加密/凭证可能仍在原生层。转前面的原生 hook/沙盒/Keystore 路线。或转服务端——WebView 加载的后端接口本身也是攻击面。

### 导出组件 / 深链接 / URL scheme 滥用
- 导出组件可能成为"读本地敏感数据的合法通道"。重点看 exported 的 ContentProvider——若它对外提供 App 私有数据(数据库/文件)且无权限校验,任意其他 App(你的恶意 App)可直接查询拿到 token/用户数据,绕过沙盒隔离。
- 逐类看:导出 Activity 是否接受 Intent extra 控制加载内容(可能注入 URL/参数);导出 Provider 的 `authority` 和它 query 返回的表(直接 content:// 查);导出 Service/Receiver 是否处理不可信 Intent 做敏感操作。判据:exported=true + 无 permission + 处理外部输入=可利用。
- 逆向找注册的 scheme(manifest 的 `<data android:scheme>`)和处理逻辑。若深链接参数被用于:加载任意 URL 进 WebView(→XSS/取 token)、拼接文件路径(→路径穿越读本地文件)、触发免鉴权操作,则可构造恶意链接诱导受害者点击。
- 转"降级/间接触发":①找是否有中间组件无保护但能转发到受保护组件;②`grantUriPermission`/`FLAG_GRANT_READ` 临时授权是否可诱导;③signature permission 但 App 签名校验薄弱时结合重打包。或直接放弃组件路,转其他本地存储维度。
- 转"主动数据读取"到"被动数据捕获":组件是"我去戳 App",若戳不动,就转 hook/沙盒/抓包等"App 自己暴露"的路线。IPC 攻击面枯竭不代表本地数据拿不到,换直接读存储或运行时拦截。

### 日志/剪贴板/临时文件的敏感信息泄露
- 有,先扫三处易泄露点:①logcat(`adb logcat` 过滤包名,开发常打印 token/请求体/密码到日志);②剪贴板(支付/登录场景 App 往剪贴板写敏感串);③临时文件/缓存(`cache/`、`/sdcard/Android/data/<pkg>/` 外部存储里的明文缓存、崩溃日志、导出文件)。
- 触发关键操作(登录/支付/刷新)同时 `adb logcat | grep -iE 'token|auth|passwd|http|secret'`。老版本 App 或未关闭 debug 日志的会直接打印完整请求/响应。判据:release 包若仍有 Log.d 明文输出就是低级泄露,白捡。
- 外部存储无沙盒保护,任意有存储权限的 App 可读。查 `/sdcard/Android/data/<pkg>/` 和根目录下 App 建的文件夹:缓存的图片/文档、导出的报表、明文数据库、下载的配置。这类数据不需要 root 就能拿。
- 说明目标 App 卫生做得好,捡漏无效,回主线。这只是低成本旁路,没货就不恋战,转回硬编码逆向或运行时 hook 主路径。别把捡漏当主攻。
- 转"片段拼图":把日志片段(如 token 前半)与其他源(抓包、内存 dump)交叉,拼出完整凭证;或用泄露的片段信息(用户 ID、请求结构)辅助服务端探测。片段本身是线索不是终点。

### adb backup / iTunes 备份提取
- 看两个开关。Android 看 manifest `android:allowBackup`——若 true(很多 App 忘了关),`adb backup -f x.ab <pkg>` 能导出私有目录,解包(abe/android-backup-extractor)后翻 shared_prefs/databases 拿明文凭证。iOS 用 iTunes/爱思助手做无加密备份后提取沙盒。
- 检查是否配了 `fullBackupContent`/backup rules 排除了敏感文件(开发有意排除某些)。被排除的正是他们认为敏感的——转其他方式(run-as、root、hook)专门取那几个文件。排除规则反而给你指了路。
- 转其他免 root 提取:①App 若 debuggable=true,用 `run-as <pkg>` 直接进私有目录;②重打包把 allowBackup 改 true 或加 debuggable 再装(需过签名校验);③退一步上 root/越狱设备。备份只是免 root 提取的一种,不是唯一。
- 加密备份需密码。若不知密码,转越狱后直接读沙盒(frida-ios-dump + 直接拷 Documents/Library),或 Keychain dump。加密备份挡住的是"备份文件解析",挡不住"设备上直接读"。
- 放弃"静态拿本地文件落地态",转"运行时拿数据":用免 root 的 frida-gadget 重打包注入(即使不能读文件,能 hook 内存/函数拿到同样的数据)。本地文件读不到,但 App 运行时把这些数据加载进内存的那一刻仍可拦截。

### 客户端加密算法逆向(自研加密协议)
- 目标是拿到算法+密钥+IV。先定位加密收口:hook `Cipher.init`(拿 key/iv/模式)和 `doFinal`(拿明文密文对)是最快的——不用读懂算法,直接拿到密钥参数。若是标准算法(AES-CBC 等),有了 key/iv 就能自己加解密任意数据。
- 转字节码/native 精读或仿真:把加密函数用 unidbg/frida 主动调用当黑盒——喂已知明文看输出,推断变换。若纯客户端可复现(无服务端随机因子),就能离线复刻加解密,进而伪造/篡改任意请求。判据:算法是否只依赖客户端可得的常量。
- 找密钥的生成源:通常客户端本地生成随机 key,再用一个"固定的上层密钥"(常硬编码/非对称公钥)加密后随包发给服务端。抠出那个固定上层密钥/私钥逻辑,就能解每包的会话密钥。转向"密钥协商流程"而非单包密钥。
- 转在线中继:不追求完全离线复刻,而是每次需要时 hook App 让它替你加密(把你要发的 payload 喂给它的加密函数,拿它的输出)。这叫"用 App 当加密预言机",绕开自己复刻算法的难题。
- 放弃解密协议,转"更高层攻击面"。加密只保护传输,但明文数据在 UI/内存/加密前函数入参处都存在——hook 业务层拿明文,或直接打服务端的其他非加密接口/逻辑漏洞。传输加密强不代表整个系统安全,绕开它找软肋。

### 内存 dump 提取运行时密钥
- 运行时 dump 进程内存搜特征。手段:Frida `Memory.scan`/枚举 ranges 后 dump,或 objection `memory dump all`,或 GDB/fridump。搜索锚点:已知格式(32 位 hex key、`eyJ` JWT、Base64 长串)、已知前后缀、或先 hook 定位大致地址再精读。
- 缩小时空范围:在触发加密操作的瞬间(hook 加密函数入口时)dump,此刻 key 刚被加载进内存最易命中;或只扫 App 自身 so/heap 的可读可写段而非全进程。用 hook 定位到 key 所在对象的引用,再顺藤读内存。
- 转"使用瞬间拦截"而非"事后 dump":直接 hook 使用密钥的函数(`Cipher.init` 的 key 参数),在它被清零前的那一刻拿到。内存卫生防的是"残留",防不住"正在用的那一刻"。
- hook native 分配/使用点:`Interceptor` 挂到解密函数,读它的入参寄存器/栈上的 key 指针。或 unidbg 仿真执行到密钥生成处直接读仿真内存。转 native 级精确拦截。
- 转"不需要密钥"的路线:既然拿不到 key,就用"App 当预言机"——让运行中的 App 替你完成需要 key 的操作(加密/签名),你只用它的输入输出。绕过"必须持有密钥"这个前提。

### 版本历史/多版本对比找回退凭证
- 转时间维度挖旧版本。从第三方 APK 归档站、应用市场历史、CDN 缓存拉多个历史版本。老版本常有:未加固的裸包、已被"修复"删掉但服务端未轮换的硬编码密钥、更弱的加密、暴露的调试端点。diff 新旧 strings/config 找差异点。
- 批量反编译后 diff:比对 assets/config、strings.xml、smali 中的常量、端点列表。重点看"新版删除或加密了什么"——被删的往往就是敏感项,而它在旧版是明文,且服务端凭证未必轮换。
- 直接验活(见凭证验活逻辑)。开发轮换代码里的硬编码,但常忘了在服务端吊销旧凭证(尤其第三方 SDK key、云 AK)。判据:验活成功=服务端没轮换=旧版考古有效。这是极高性价比的旁路。
- 转"包内历史残留":最新包里也可能有历史遗留——注释掉的旧端点、`.bak` 资源、混入的测试证书、git 泄露的痕迹。或转应用的 Web/API 版本找旧接口。
- 回运行时主线。考古是低成本旁路,没货就转动态 hook/内存/抓包。时间维度枯竭,回到空间维度(当前运行态)继续。

### 桌面客户端(Electron/asar)本地存储与硬编码
- Electron 几乎是"带壳的网页",极易挖。核心是 `resources/app.asar`——用 `asar extract` 解包直接得到 JS/HTML 源码,里面硬编码的 API 端点、密钥、鉴权逻辑基本裸奔。本地数据在 `%AppData%/<app>/` 下(Local Storage、IndexedDB、Cookies、config.json)。
- 前端级混淆很弱:美化(beautify)后读,或直接在 Electron 里开 DevTools(很多没禁用)运行时读变量。或改 main.js 注入代码打印。Electron 的"逆向"难度接近读网页,别用移动端那套重工具。
- 转运行时:①`--inspect` 挂调试器;②替换/patch main 进程注入代码;③从内存 dump(V8 堆快照)拿明文。bytenode 编译挡静态,但运行时 V8 里仍是明文函数。
- 换工具链:.NET 用 dnSpy/ILSpy 反编译(常直连数据库,连接串+密码硬编码在配置或代码里,极高价值);C++ 用 IDA/ghidra。本地数据看安装目录、`%AppData%`、注册表(HKCU 下常存凭证)、Windows 凭据管理器。
- 不,是跳板起点。桌面端(尤其 C/S 架构 ERP/OA)常硬编码数据库直连串——直接连库=拿下核心数据+可能通过数据库提权(存储过程执行命令等)横向进内网。转"数据库/内网横向"维度,客户端只是把你送进了服务端后院。

### 反调试/反 Frida 对抗
- 先识别检测类型:反调试(`ptrace` 自附加、`TracerPid` 检查)、反 Frida(扫端口 27042、扫内存里 `frida`/`gum` 字符串、检测 `frida-agent` 线程/maps)、反 Xposed/root。抓崩溃前调用栈或 hook 常见检测 API 定位。
- 按检测手段对症:改 frida-server 默认端口/进程名;用 Gadget 模式(改名、非标准端口)规避端口扫描;hook `open`/`read` 对 `/proc/self/maps`、`/proc/net/tcp` 的读取过滤掉 frida 痕迹;或用魔改版对抗字符串扫描。
- hook `ptrace` 让 `PTRACE_TRACEME` 返回成功、让检测 TracerPid 的读取返回 0;或用不依赖 ptrace 的插桩方式。native 反调试则在 IDA 里 patch 掉检测分支。
- 换战场,不在"有对抗的真机进程里"玩:①unidbg/qiling 仿真执行目标函数——纯净环境无任何反调试触发;②静态硬 patch 后重打包(需过完整性校验);③物理旁路:直接抓包+读落地文件,根本不注入进程。反调试保护"进程内动态",绕到进程外去。
- 回退到纯黑盒:只观测输入输出(网络请求/响应、UI 行为、文件变化),用行为差分推断逻辑。放弃拿内部密钥/算法,改在服务端接口层找漏洞。对抗再强也改变不了它对外交互的可观测性。

### 第三方 SDK 硬编码凭证的横向价值
- 分级看。多数是"设计上就要放客户端"的公开 key(如地图 JS key),价值有限;但有些是 secret 级别(能调管理 API、发全员推送、读用户列表)。判据:该 key 能否调用"管理面/服务端"API 而非仅客户端 SDK。查 SDK 文档区分 client key vs server secret。
- 推送 SDK 的 MasterSecret/AppSecret(可群发推送做钓鱼/DoS)、IM SDK 的管理密钥(可读写任意会话、拿用户资料)、短信/邮件 SDK 凭证(可发任意短信,消耗+钓鱼)、对象存储 SDK 的完整 AK/SK(见云凭证链)、地图 web 服务 key(可被盗刷)。
- 用它调服务端管理 API:枚举用户、读消息、发消息。这可能直接拿到大量用户数据或做定向社工。转向"第三方后台=另一个服务端攻击面",硬编码只是钥匙。
- 转它们的"间接价值":①暴露的 project/app id 帮你摸清目标技术栈和其他资产;②某些 SDK 的调试/配置接口可能越权;③Firebase 类的 config 可能连着可未授权访问的数据库(见后端配置链)。公开 key 也是资产测绘线索。
- 回目标应用自身的凭证:第三方 key 只是旁支,主目标的服务端凭证/端点才是核心。转去挖自研 API 的鉴权、自研加密、自研端点。别在第三方公开 key 上过度投入。

### 后端配置泄露(Firebase / 云函数 / 内部端点)
- 分类这些端点:生产 API、测试/预发(`test.`/`dev.`/`uat.`——鉴权常更弱)、内部服务(`internal`/内网域名/IP——暴露即高危)、云托管(`*.firebaseio.com`、`*.cloudfunctions.net`、对象存储域名)、第三方回调。优先测试环境和内部端点。
- 试未授权访问:Realtime Database 直接 `https://<project>.firebaseio.com/.json` 看规则是否 `true`(公开可读写);Firestore/Storage 同理试匿名读写;Firebase Auth 的 api key 可尝试匿名注册/枚举。判据:很多 Firebase 因规则配成 `allow read: if true` 导致全库裸奔。
- 记录为"内网横向目标"。这些是资产测绘的金矿:一旦通过其他途径(SSRF、VPN、已入内网)能触达,这些内部 API 常无认证或弱认证。转向"把外部信息喂给内网阶段",客户端硬编码给你画了内网地图。
- 转"找弱认证的同源资产":测试/预发端点(常与生产共库但认证弱)、老 API 版本(`/v1/` 未下线但无新版校验)、文档/健康检查/actuator 类暴露端点。或用挖到的凭证配这些端点做认证。
- 回客户端-服务端交互的运行时观测:静态端点列表不全,抓包能看到静态没有的真实调用端点和参数结构。转动态抓包补全攻击面,再针对真实流量找逻辑漏洞。

### 客户端到服务端的信任边界穿透
- 明确客户端只是"信任边界的钥匙保管处",真正目标在服务端。把客户端产物转化为服务端攻击弹药:用逆向出的加密算法伪造合法请求、用硬编码凭证认证、用暴露的端点扩面。从"分析设备"正式转入"打服务端"。
- 客户端加密/签名的本质是"证明请求来自合法 App",但你已逆向出算法/密钥=你也能生成合法请求。用它构造任意 payload 调服务端接口,此时服务端把你当合法客户端——去打它的越权、注入、逻辑漏洞。客户端保护反而给了你"可信身份"。
- 测客户端本应校验的东西改到服务端会不会被接受:改价格、改数量、改用户 ID、改权限标志。若客户端本地算好价格直接传服务端且服务端不复核,篡改即生效。判据:"客户端计算/校验、服务端照单全收"=信任边界缺陷。
- 转"用真实 App 产生的合法请求做变异":不自己伪造,而是抓真实请求后在有效期内做最小篡改重放(改一个业务参数,保留合法签名结构)。或用 App 当签名预言机替你签改后的数据。防重放挡随机伪造,不一定挡"合法请求的微调"。
- 转其他信任边界:①横向到该厂其他 App/Web(常共用后端/SSO,一处凭证通吃);②供应链(第三方 SDK 后台、CI/CD);③社工/内部人员。单个 App→服务端打不穿,就换攻击面,别只盯一个入口。

### 硬编码非对称私钥/证书的利用
- 通常更值钱,且用途不同。判断它是什么私钥:①TLS 客户端证书私钥(mTLS,用于连服务端);②签名私钥(签请求/JWT/更新包);③业务数据加解密私钥。不同用途利用路径不同,先看代码里它被喂给哪个 API。
- 你能伪造任意合法签名的 token/请求。若是 JWT 签发私钥,伪造任意用户/管理员身份;若是请求签名私钥,伪造任意 API 调用通过服务端验签。这是"以合法身份为所欲为"级别的漏洞。
- 密码大概率也在客户端:硬编码在代码里、在同目录 config、或从固定字符串派生。grep keystore 加载处的密码参数,或 hook `KeyStore.load` 拿密码。判据:客户端要用这证书,就必须能拿到密码,你也能。
- 高危:能签发恶意更新。若 App 用此公钥验更新包,你用私钥签个恶意包→通过验签→推给用户=供应链投毒/RCE。转向"更新机制"攻击。前提是能劫持更新下发通道(中间人/DNS/服务端)。
- 转组合利用:私钥配合其他硬编码因子(设备指纹算法、时间戳签名)凑齐完整凭证;或私钥虽换但揭示了签名机制,帮你理解并攻击新机制。或回退到用真实 App 当签名预言机。

### 硬编码凭证的权限/密级判定与止损
- 按"密级×可达性"排序,别平均用力。密级:能拿服务端管理权/数据库/云主控的 > 单用户 token > 公开 client key。可达性:验活成功且权限大的优先。先花 10 分钟给每个验活+探权限边界,画出价值地图,再 all-in 最高价值的那个。
- 最小探测:云凭证查身份(是主账号还是受限子账号)、token 解析 scope/role、API key 试一个管理动作看放行否。判据是"最坏情况它能造成多大破坏"——据此决定投入。别对一个只读 client key 花几小时。
- 立即降速并改隐蔽策略:换出口 IP、模拟正常客户端 UA/请求特征、降低频率、避开明显危险动作(批量枚举、删改)。判据:红队要的是"证明可利用"而非"炸醒蓝队"。必要时先固化证据(截图/最小 PoC)再停手。
- 别在死凭证上恋战。转正交维度:①运行时抓"活的"凭证(App 登录后拿到的 session/临时 token 比硬编码的更有效);②转端点/协议逆向找服务端漏洞;③转其他攻击面(Web、其他 App)。硬编码枯竭=转"运行时凭证"或"服务端逻辑"。
- 设判据止损:若连续 N 个凭证都无法转化为"服务端实际权限提升",说明这个 App 的硬编码方向已到顶,该整体换赛道(换目标/换攻击面),而不是继续在同一维度挖第 6、7 个凭证。识别边际收益归零并果断转向。

### 派生密钥/设备绑定凭证的处理
- 找派生函数并判断输入可控性。若派生只依赖客户端可获取的稳定输入(包名、固定盐、设备 ID),你就能复现:抠出派生逻辑,在任意环境算出同样的 key。判据:派生的所有输入你是否都能拿到并固定。
- 别复刻,直接 hook 派生函数的返回值——它算出 key 的那一刻你截获即可。或用 unidbg 仿真调用派生函数喂输入拿输出。运行时拦截永远比静态复刻算法省事。
- 转"抓下发+当预言机":抓服务端下发随机因子的那次交互;或每次需要时让 App 替你派生。放弃离线固定 key 的想法,转"在线获取每次的有效 key"。
- 转设备指纹伪造:逆向出它上报哪些指纹(hook 采集函数),在你的环境伪造成目标设备的指纹值一致上报。或直接在目标真机/其镜像环境操作。把"设备绑定"转成"设备伪装"问题。
- 转"就在合法环境里操作":不追求把凭证搬走离线用,而是在已通过所有校验的真实 App 运行态里,hook 业务函数直接执行你要的操作。既然搬不走钥匙,就在门内动手——放弃"提取凭证"改为"劫持已授权会话"。

### 本地 SQLite / 结构化数据库分析
- 拉出来用 sqlite 工具直接开,先 `.tables` 看表名:`user`、`account`、`token`、`session`、`message`、`config`、`kv` 这类高价值优先。看列名找 `password`、`token`、`secret`、`cookie`、`phone`、`idcard`。很多 App 把聊天记录、账号、缓存的接口响应明文存 SQLite。
- SQLCipher 需密钥,而密钥在客户端。转"找 SQLCipher 密钥":hook `SQLiteDatabase.openOrCreateDatabase`/`net.sqlcipher` 的 `openDatabase` 拿传入的 password 参数,或 hook native `sqlite3_key`。拿到 key 后本地用 SQLCipher 工具解开。判据:App 能读库=key 可得。
- 行为触发定位:操作前后 dump 数据库 diff,新增行所在表即目标。或 hook SQL 执行(`execSQL`/`rawQuery`)打印所有语句,看 insert/update 打到哪张表。
- 转字段级解密:找读取该字段后做解密的代码,hook 解密函数拿明文。字段加密的 key 同样在客户端。这退化成前面的"客户端加密算法"问题。
- 转 UI/内存展示层:数据最终要显示给用户,hook 展示前的 getter 或直接从渲染层内存捞明文。数据库怎么加密都防不住"App 自己解密来渲染"。

### React Native 应用的 bundle 与本地存储
- 核心在 `assets/index.android.bundle`(打包后的 JS)。它常是明文或仅 minify——直接 grep 端点、apikey、token、鉴权逻辑,和读压缩后的前端 JS 一样。本地存储用 AsyncStorage,落地在 `/data/data/<pkg>/databases/RKStorage`(SQLite)或 files,常明文存 token。
- 转 Hermes 反编译:用 hermes-dec/hbctool 把 `.hbc` 反汇编回可读的伪代码/字符串。字符串常量(端点、key)往往仍能直接 strings 提取,逻辑需读 Hermes 汇编。
- RN 走 JS Bridge 和原生通信,可 hook 原生桥接层(`ReactContextBaseJavaModule` 的方法)看跨语言传的数据,或开 Metro/远程调试(dev 版)。release 版转 Frida hook 底层网络/加密函数。
- 回到"框架无关"的运行时层:不管 JS 怎么打包,最终网络请求走原生 OkHttp/native、加密走标准库——转 hook `Cipher`/网络收口拿明文,以及抓 AsyncStorage 的 SQLite 落地文件。绕开 JS 层直接在原生边界拦截。
- 转 hook AsyncStorage 读取 API 的返回值(`getItem` 结果),在 JS/桥接层拿解密后明文;或内存 dump。落地加密防不住读取时解密的那一刻。

### 客户端硬编码作为内网/横向的跳板
- 把客户端当"情报源"看:硬编码里常有内网域名/IP/端口、内部服务名、运维后台地址、数据库连接串、内部 API path、员工/测试账号。这些是内网资产测绘的一手情报,即便当前打不通,进内网后立刻能用。系统性提取归档。
- 标记为"落地内网后的即用弹药"。判据:这些内部服务通常无外网暴露但内网无强认证。一旦有了内网立足点(VPN、SSRF、边界机),这些凭证直接横向。别因为现在连不上就丢弃。
- 先探可达性和认证强度:很多管理后台图方便挂在能访问的地址且弱口令/默认口令。若客户端还硬编码了后台账号(测试/演示账号)直接试。管理后台一旦进=大范围控制。
- 转"先拿立足点再回头用这些情报"。把内网情报存好,回到"如何进内网"的正交问题上:业务后端 RCE、SSRF、VPN 凭证、钓鱼。情报不会过期,先解决可达性。
- 低权账号也是"内网身份":用它认证内部系统后找越权、找它能看到的内部文档/wiki/代码仓(常有更多凭证)、做内部信息收集。低权账号是内网信息收集的合法入口,不是终点。

### 客户端调试后门 / 隐藏配置开关
- 搜特征:`debug`、`isTest`、`developer`、`backdoor`、`admin`、`gm`(游戏后台)、`switchEnv`、`bypass` 等标志位;搜隐藏手势/连点触发逻辑;看 BuildConfig.DEBUG 分支里被条件屏蔽的功能。开发常留"内部构建才开"的危险功能,而开关就在客户端可翻转。
- 翻转开关:hook BuildConfig.DEBUG/isTest 返回 true,或改本地配置,或 patch 条件跳转。激活后可能解锁:环境切换(切到测试后端)、日志详情、跳过鉴权、内部菜单、模拟数据。判据:这些功能设计时假设"只有内部人能触发",翻转后你就是内部人。
- 高价值:切到测试环境后,鉴权/风控常更弱,数据可能与生产共享或含真实数据。切过去打测试后端往往比硬刚生产容易得多。这是从"打生产"正交转到"打防护更弱的同源环境"。
- 转"后门揭示的攻击面"而非后门本身:后门代码泄露了内部接口路径、参数格式、特殊 header——即使功能被服务端拦,这些情报可用于直接构造对服务端的攻击。后门是地图,不一定是门。
- 回主线的硬编码/运行时路径。后门是运气型旁路,没有就算了。转回系统性的凭证挖掘和服务端穿透,别执着于"一定有后门"。

### iOS 目标:砸壳与沙盒取证的特殊路径
- iOS App Store 包有 FairPlay 加密(可执行段密文),静态直接反汇编看到的是密文,必须先"砸壳"脱 DRM。判据:先确认包来源——越狱设备砸壳(frida-ios-dump/dumpdecrypted 运行时 dump 解密后 Mach-O)是主路;拿到解密后的二进制再 class-dump/Hopper/ghidra 分析。企业签/开发包可能未加密可直接分析。
- 转替代:①用已越狱环境或云真机砸壳后拿解密 IPA;②只做静态字符串/资源分析(`Payload/App.app` 里的 plist、bundle 资源、embedded provisioning、`.storyboard` 常有硬编码线索,这部分不加密);③frida-gadget 免越狱重签注入(需重签名和 sideload)。判据:能拿解密二进制才谈完整逆向,否则先榨明文资源。
- 沙盒 `Documents/`、`Library/Preferences/*.plist`(对应 SharedPreferences,常明文)、`Library/Caches`、本地 `.sqlite`(Core Data)、`Library/Cookies`;凭证在 Keychain(对应 Keystore,但 keychain-dumper 可整体导出)。iOS 的 Keychain 往往比 Android Keystore 更容易被整体 dump。
- 转越狱隐藏:用 Liberty/Shadow/A-Bypass 这类隐藏越狱特征,或 hook 检测函数(`fork`/`stat` 对 `/Applications/Cydia.app`、`/bin/bash` 等路径的检测)。原理同 Android root 检测绕过——先净化环境再作业。
- 转"平台无关"的服务端边界。同一业务的 iOS/Android/Web 通常共用后端——转去逆向更易搞的 Android 版或直接抓 Web 端,拿到端点和协议后,服务端漏洞与客户端平台无关。绕开难啃的 iOS 客户端,从同源软目标进服务端。

### 抓包看到加密流量,但目标是伪造/篡改请求
- 先定位加密边界:请求是整体加密还是仅签名(明文+sign 字段)。若是明文+签名,只需复现签名算法就能改参数;若是整体加密,需拿加解密能力。先判类型再定策略,别一上来就啃最难的整体加密。
- hook 生成 sign 的函数(常是 `参数排序+拼接+固定salt+MD5/HMAC`)拿到算法和 salt。复现后即可任意改参数重新算 sign 提交。判据:salt/密钥在客户端可得=签名可伪造=服务端验签形同虚设。
- 用"App 当签名/加密预言机":搭个中间层,把你要发的改后 payload 喂给 hook 住的 App 加密/签名函数,拿它的输出再提交。适合算法太复杂、只需少量请求的场景。牺牲自动化换省事。
- 转"在有效期内的实时中继":用 mitmproxy 脚本挂 App 实时签名,或让 hook 后的 App 在时间窗内即时生成。时间戳/会话因子挡"离线批量伪造",挡不住"实时借 App 之手签名"。
- 转"不伪造,只重放真实请求找逻辑漏洞":用 App 正常操作产生真实合法请求,在其中找越权(改个 ID 服务端放行)、竞态、数量/价格未复核。或转服务端其他弱防护接口。防伪造挡不住"合法请求本身暴露的服务端逻辑缺陷"。

## 小程序/H5/移动API攻击面

### 拿到一个APK/IPA/小程序包，第一步做静态盘点还是直接抓包
- 先静态盘点，成本最低且不惊动风控。解包看三样东西定方向：①网络域名/接口清单（在字符串、资源、配置里搜 http、api、host、Base_URL）；②鉴权与加密线索（sign、token、secret、AES、RSA、appKey 关键字）；③加固/壳与SDK清单。静态先画出"后端长什么样"，再带着问题去动态抓包，效率比盲抓高一个量级。
- 大概率是加固/字符串加密。判据：DEX 异常小、有明显 native so 承载逻辑、字符串大量是密文或反射调用。此时静态收益递减，转动态。
- 硬编码凭据（第三方云AK/SK、推送/短信/地图key）、测试/debug 开关、以及接口的整体命名规律（RESTful 路径前缀、版本号 /v1/ /api/）。命名规律能让你后续枚举未公开接口。
- 转正交维度——放弃"读客户端"，改"看客户端说的话"。直接上动态抓包/插桩，把注意力从"逆向文件"切到"逆向流量与运行时"。客户端再怎么加固，最终都要发网络请求，流量是绕不过去的暴露面。
- 留下：核心业务接口的域名、疑似鉴权参数名、加密算法类型（对称/非对称）。这样动态抓到密文时你能立刻对上号，而不是从零猜。

### HTTPS 抓不到包，先怀疑什么
- 按概率排查：①App 用了系统代理不感知（很多用 OkHttp 自定义，不走系统代理）→ 需要透明代理/VPN模式抓；②证书固定 SSL Pinning → 握手直接失败；③App 内置了自己的 CA 校验或双向认证。先看现象：完全无流量往往是"不走代理"，握手 alert/断开往往是 Pinning。
- 基本确认 SSL Pinning。此时不要在代理层硬刚，转到运行时——用插桩框架 hook 掉证书校验函数。
- 怀疑三点：强制走 native 层网络栈、检测到代理直接罢工、或用了非HTTP协议（自定义TCP/QUIC/WebSocket over 443）。抓一份全端口 pcap 看它到底往哪连、用什么协议，别只盯 HTTP。
- 转正交维度：从"中间人"转到"端点旁路"。既然中间截不到，就在客户端进程内部截——hook 加密函数的明文入口/出口（在 encrypt 前、decrypt 后拿明文），或直接读发送前的 buffer。绕开TLS本身，在应用逻辑层拿数据。
- 优先 hook 语言运行时里的高层 API（如 OkHttp 的 Request/Response、系统 HTTP 客户端），比 hook 底层 socket 拿到的数据更结构化、可读性更好。拿不到再往下沉到加解密函数。

### SSL Pinning 绕过选哪种打法
- 先试通用 hook 脚本（覆盖常见网络库和系统校验点），成本最低、五分钟见效。判据：脚本注入后握手是否恢复。它能过掉绝大多数"标准写法"的 Pinning。
- 说明是非标准实现：可能在 native so 里做证书比对，或用了自研校验、或校验点被混淆。通杀脚本只覆盖高层 Java/系统 API，覆盖不到 native。转向：定位 so 里的校验函数。
- 动态 trace 网络握手前后被调用的 so 函数，或在 so 里搜证书/公钥指纹的常量（Pinning 必然内置一份期望指纹）。找到比对函数，hook 其返回值恒真即可。
- 转正交维度：放弃"让App相信我的证书"，改"用App自己的证书通道"。既然它信自己内置的公钥，就不做中间人了——回到端点旁路，直接 hook 明文，让 Pinning 形同虚设。绕过认证 ≠ 必须做MITM。
- 当目标没有 App 级签名校验、且你需要长期稳定复现（给队友/自动化用）时才做。它一劳永逸但重，且遇到签名校验会连锁触发另一个绕过任务，短期打点不划算。

### 客户端逆向太硬，转攻API本身
- 是，重新评估：客户端只是"接口的调用者"，真正的攻击面是后端API。只要你抓到过哪怕一个接口的完整请求（域名+路径+一次合法签名），就有了 API fuzz 的支点。把精力从"打穿客户端"转到"直接和API对话"。
- 三个方向：①按路径规律枚举同类接口（/user/info → /user/list、/order/detail）；②翻小程序/H5版本（往往加固更弱、接口一致）拿到更全的接口清单；③找接口文档泄露（swagger、api-docs、测试环境）。
- 先判断签名覆盖范围：很多 sign 只签了部分参数或只防篡改不防重放。测试：改一个未被签名覆盖的参数看是否仍成功；或直接重放原请求改越权目标（id 换成别人）——重放合法签名往往能打越权，根本不需要重算 sign。
- 转正交维度：把"离线算签名"变成"在线借签名"。让真客户端跑起来，通过 hook 暴露一个本地签名服务（把待签数据喂进去、拿签名出来），你的 fuzz 工具调用它。用它自己的算法给你打工，不必逆向出算法。
- 退到最外层——找同一后端的其他入口：官网/PC端/合作方开放API/历史APP版本，它们常共享后端但鉴权更松。攻击面是"后端"，不是"这一个App"。

### 识别加固壳并决定要不要脱
- 先问自己：我脱壳是为了拿字符串/接口，还是为了改逻辑？如果只想拿接口和加密算法，动态 hook 往往比脱壳快得多——脱壳是重活，只有需要完整静态审计时才值得。先识别壳厂商（特征目录、so命名、加载流程），判断成熟脱壳方案是否现成。
- 上，但注意版本对抗——新版壳常有反脱壳。判据：脱出的 DEX 是否完整（方法体是否被抽空、CodeItem 是否 nop）。抽取型壳脱出来可能只有空壳方法，需要主动调用/内存dump补全。
- 说明是高强度保护，静态还原成本极高。别硬啃单个函数。转向：只在运行时观察这个函数的输入输出（hook 边界），把它当黑盒——你要的是行为，不是源码。
- 转正交维度：从"还原代码"转到"观测运行时状态"。壳保护的是静态形态，保护不了运行时内存——它终究要在内存里把明文DEX/密钥还原出来才能执行。切到内存 dump / 运行时 trace，在它最脆弱的"执行瞬间"取物。
- 设时间盒（如1小时）。脱壳是手段不是目的，超时就切hook或切API面。红队要的是突破口，不是把这个壳研究透。

### 小程序包怎么拿、怎么还原
- 小程序包在设备本地有缓存（加密的 wxapkg）。路径：用已 root 的安卓/模拟器打开一次小程序触发下载，从微信数据目录取包，再用现成解包工具还原成 wxml/wxss/js。小程序比 App 好打——代码几乎是明文 JS，加固很弱。
- 新版包做了简单加密，但算法公开、有现成解密脚本（需要设备相关的解密参数）。拿到解密key后一键还原。这一步基本是流程化的，卡住多半是包路径或版本对不上。
- 直奔三处：①request/接口调用（小程序网络请求域名在后台配置里是白名单，反查能拿到全部后端域名）；②硬编码的 appid/key/云环境ID；③业务逻辑判断（前端做的鉴权/金额校验，几乎必然可绕）。小程序大量把逻辑放前端，是越权和逻辑漏洞的富矿。
- 转向云开发攻击面：云函数调用、云数据库直连。前端代码里能翻到云环境ID和数据库集合名；小程序云数据库常有过松的安全规则（前端直接读写），直接构造云调用尝试越权读写整张表。这是和"打HTTP接口"完全正交的一条线。
- 转向——小程序本质是H5+JS，用开发者工具加载还原后的源码本地跑，或直接以拿到的域名清单去打后端API，绕开小程序客户端本身。

### 挖硬编码密钥后怎么判断价值
- 先分类型再验活。看它属于哪个云/服务（对象存储、短信、推送、地图、IM），不同服务危害天差地别。验活方式：用对应云的 CLI/SDK 拿这对密钥做一次最小权限探测（列举资源）。判据：能否成功调用。死key一文不值，活的对象存储key可能直接接管整个存储桶。
- 有。枚举它到底能干什么——很多 App 图省事给了过大权限。逐个服务/动作探测边界。即便只读，也可能读到全量用户上传文件/备份。别因为一个动作被拒就丢掉。
- 它的价值在"解密流量/伪造签名"。对称key能解请求体密文、伪造合法请求；RSA私钥若在客户端（危险的错误设计）能伪造服务端签名或解密。先确认它在通信中扮演的角色，再决定是拿来解包还是拿来伪造。
- 转正交维度：从"静态捡现成的key"转到"动态从内存抓活的key"。很多真正的密钥是运行时由服务端下发或本地生成的，静态里根本没有。切到运行时——在加解密函数被调用时 dump 参数，活体取密钥。
- 建立优先级：云对象存储/短信/支付类key优先验；地图/统计类key低优先。按"泄露后危害"排序，而不是按发现顺序。

### 移动API的签名机制怎么拆
- 目标是搞清"sign = f(哪些数据, 什么算法, 什么key)"。方法：抓多组请求做差分——对比只改一个参数时 sign 的变化，推断哪些字段参与签名、是否含时间戳/nonce。同时静态/hook 定位签名函数。先把"签名覆盖哪些字段"搞清楚，往往发现它没签全。
- 意味着未被覆盖的参数可以随便改而签名依然有效——这就是突破口。比如 sign 签了业务参数但没签 userId/orderId，那越权直接成立。先攻"签名盲区"，比逆向算法性价比高得多。
- 别死磕反编译。hook 签名函数入口，打印它拿到的原始待签串和输出——一眼就能看出拼接规则和算法（MD5/HMAC 的长度特征很明显）。key 也在入参里。运行时观测 >> 静态逆向。
- 转正交维度：不逆算法，做"签名预言机"。让客户端持续运行，hook 出一个可被外部调用的签名接口，你的工具把任意 payload 发给它、拿回合法 sign。把不可逆的黑盒变成你的签名服务。
- 说明签名有会话依赖。转向：先走正常登录流程拿到当前会话的盐，再在会话有效期内批量重放/构造。或直接用签名预言机方案——它自带会话状态，不用你手动管理盐。

### 越权(IDOR)测试的推进与判据
- 准备两个账号A、B（或一个账号+一个已知他人id）。用A的会话去请求B的资源id，看是否返回B的数据。判据很硬：返回了不属于A的数据即越权成立。没有第二账号时，先改id探测返回差异（404 vs 403 vs 200带数据）。
- 不一定。检查id是否被间接引用/加密：改成加密id、改成用户名、改成手机号等其他标识试试。很多系统只在主id上做了校验，旁路标识没校验。也测批量接口、导出接口、老版本接口——校验强度常常不一致。
- 先看能否拿到别人的密文id（列表接口、分享链接、消息推送里常泄露他人加密id），拿到就能直接替换。加密只是遮挡，不等于授权校验。或者结合签名/加密算法自己造密文。
- 转正交维度：从"水平越权"转到"垂直越权/功能越权"。普通用户去调管理接口（admin路径、后台API）、去调本不该出现在他角色下的功能。前端隐藏≠后端鉴权，很多管理接口只靠前端不显示按钮来"保护"。
- 转"越权的读写不对称"——很多接口读校验严但写/删校验松，或反之。分别测GET和POST/DELETE。再转"越权的时序"——状态流转接口（订单待支付→已支付）常缺校验，可跳过步骤。

### 短信/验证码类逻辑漏洞的决策
- 五个经典方向并行排查：①验证码可爆破（4位无锁定/无频率限制）；②验证码在响应里回显（返回包直接带code）；③验证码不绑手机号（A手机的码能验证B）；④短信轰炸（无频率限制）；⑤万能码/测试码（000000、123456）。先看响应包——回显是最快的一击必杀。
- 转攻"绑定关系"和"复用"：同一个码是否多次可用、验证成功后是否失效、A的验证态能否用于B的操作。逻辑漏洞常不在"猜对码"，而在"码和身份的绑定/生命周期"没做好。
- 攻"换token"这一步：验一次码拿到的token能否复用于多次/多人操作、能否越权换成别人的token、token是否可预测。分离设计常在"码→凭证"的转换处漏校验。
- 转正交维度：从"验证码本身"转到"验证码保护的功能"。找那些本该验码却漏了的入口——改密、改绑手机、支付确认，看是否存在无需验码的旁路接口（老接口、H5接口、内部接口）。同一敏感操作往往有多个入口，校验强度不一。
- 有，转向图形验证码/滑块的绕过（识别、打码平台、参数复用）作为爆破前置，以及登录/注册接口的用户枚举（不同错误提示区分账号是否存在），为后续密码喷洒铺路。

### H5/WebView 混合应用怎么找洞
- 先定位WebView加载的URL和它开放的能力。关键看：①是否加载可控URL（外部链接、参数可控的url）→ 可能XSS/钓鱼；②是否 addJavascriptInterface 暴露原生方法给JS（JSBridge）→ JS可调原生能力，风险巨大；③是否开启 file:// 访问和 setAllowUniversalAccessFromFileURLs。
- 尝试加载我方页面到它的WebView里，从而调用它注入的JSBridge。判据：能否让WebView跳到任意域。如果能，你的JS就跑在有原生桥的上下文里，可调用暴露的native方法（读文件、拿token、调支付）。
- 找白名单绕过：自家域下的XSS（有反射/存储XSS就能在白名单内执行JS）、子域接管、或白名单校验用了弱匹配（域名后缀/包含判断可被 evil.com/self.com 或 self.com.evil.com 绕过）。桥的安全强依赖"谁能在白名单域执行JS"。
- 转正交维度：从"客户端WebView"转到"H5页面本身对应的后端"。H5页面调的接口和App共用后端或独立后端，直接以浏览器打开H5、抓它的API打——H5的鉴权和加密通常比原生App弱得多，是同一后端的软肋入口。
- 有：本地HTML/资源的路径穿越、WebView缓存里的敏感数据、以及 intent scheme / 自定义scheme 唤起WebView时的参数注入。把WebView当成"App内的浏览器"，浏览器的洞它基本都可能有。

### deeplink/URL Scheme 劫持与滥用
- 先枚举它注册了哪些scheme/host/path（清单文件里都有），再看这些入口把参数传给了谁。关键问题：外部可调起的组件是否处理了不可信参数——跳转URL、加载WebView、执行动作。可被任意应用/网页唤起 + 参数流入敏感操作 = 攻击面。
- 测开放重定向和WebView注入：让它跳到我方页面。若目标WebView带JSBridge或带登录态，就能钓token、调原生能力。判据：外部构造的链接能否让App加载/跳转到任意地址。
- 测"一键动作劫持"——诱导用户点一个链接就完成敏感操作（CSRF式）。看动作是否二次确认、是否校验来源。移动端的组件调用常缺来源校验，外部可静默触发。
- 转正交维度：从"外部唤起"转到"组件导出"本身。同一App里被导出的Activity/Service/Provider（exported=true）可被同设备其他应用直接调用，绕过scheme层。ContentProvider 越权读写、导出Activity的参数注入，是和deeplink正交的一条本地攻击线。
- 剩"网页→App"的跨界攻击：一个网页里的链接就能触发App行为，配合WebView信任链可做远程钓鱼/token窃取。这是移动端少见的"远程可达"面，值得深挖。

### 客户端本地存储的敏感数据
- 系统性翻本地存储：SharedPreferences/plist、SQLite数据库、缓存文件、SD卡目录、keystore/keychain。搜关键字 token、password、secret、id。判据：是否明文存储凭据。很多App把token、甚至账号密码明文写在本地。
- 找解密key的位置——十有八九也在客户端（硬编码、或从设备id派生、或在keystore）。客户端存储加密的悖论是"密钥也得在客户端"，所以几乎总能本地解。定位加密函数，hook 或提取key。
- 验证它的权限和有效期：是长期token还是短期？能否直接用于API调用（拿它去打接口）？能否跨设备复用（说明服务端没绑设备）？长期token+无设备绑定=账号可被持久接管。
- 转正交维度：从"落盘存储"转到"运行时内存"。数据不落盘不代表不存在，它一定在内存里出现过。切到内存dump/运行时hook，在token被使用的那一刻截获。存储扫描扑空就转内存取证。
- 转向"备份"和"日志"两条软路：App是否允许调试备份（backup=true 可无root导出数据）、是否往系统日志/崩溃上报里打印了敏感信息。这两条常不需要root就能拿数据。

### Root/越狱检测挡住了动态分析
- 先确认是root检测。绕过分层次：先试通用root隐藏方案（隐藏su、denylist、常见检测点hook）。判据：App能否正常进入。多数App用的是标准检测（检查su文件、包名、属性），通杀方案能过。
- 说明有自定义/native检测点。转向：trace App启动时读了哪些文件、调了哪些系统属性、fork了什么进程，逐个定位它的检测逻辑，针对性hook使其返回"干净"。检测点再多也是有限集，逐个敲掉。
- 别在有root的环境硬碰。转正交维度：换到"不需要root的分析路径"——非root抓包（VPN模式）、非root的frida gadget注入（重打包内置）、或直接在模拟器/云真机上跑（有些检测对模拟器反而更弱或你能改底层）。改变战场而非在原战场硬刚。
- 回到最正交的一招：放弃动态分析客户端环境，全力转API面。root检测保护的是"客户端运行环境"，它保护不了后端接口。你已经从静态或一次抓包拿到接口，就绕开客户端直接打API。
- 看你的目标：若只为抓接口，绕检测常常得不偿失，直接VPN抓包或打API更快。只有当核心逻辑必须在真机运行时才值得投入绕检测。手段服务目标。

### Frida/插桩被反检测怎么破
- 先确认是anti-frida。特征：注入即崩、检测到frida端口/进程/内存特征后退出。先试对抗方案：改frida默认端口、改进程名、用gadget方式而非server方式、隐藏内存特征。判据：能否稳定注入不崩。
- 常见检测点：扫描内存中的frida字符串、检查maps里的可疑库、检测特定线程/文件描述符、TracerPid。转向：定位它的检测函数（trace 崩溃前调用栈），hook 掉检测本身，或用更隐蔽的注入方式（先注入再抹痕迹）。
- 转正交维度：换插桩载体。从frida换到其他机制——ptrace based调试器、内核层hook、或干脆用静态patch（把检测跳转nop掉后重打包，但要处理签名校验）。不同插桩技术的检测覆盖不同，换武器换掉它的检测面。
- 退回纯静态+网络两条不需要进程内插桩的路：静态还原算法（虽慢但不触发运行时检测）、纯被动流量分析（如果能突破Pinning就在网络层看）。以及回到API直打——不进它的进程，它的反插桩就打不到你。
- 设边界：反检测是军备竞赛，投入产出比会骤降。核心资产（密钥、算法）一旦拿到就撤，转向用成果打后端，而不是把这个App的所有保护都研究穿。红队是拿结果，不是做逆向教科书。

### 登录态/Token 机制的分析路径
- 抓登录流程，看它发的是什么凭证：JWT、opaque token、cookie、还是自研签名。关键判据：token是自包含的（JWT可解）还是服务端存储的。JWT先解开看payload（角色、userId、过期），常有可篡改点。
- 经典四查：①alg=none 是否被接受；②弱密钥可爆破HMAC；③kid注入/jku指向可控；④payload里角色/id可改后服务端是否校验。改一个字段重放看是否生效。JWT的信任常常放错地方。
- 转攻token的"生命周期和绑定"：是否长期不失效、登出后是否真失效、是否绑定设备/IP、是否可预测/枚举。拿到一个token能用多久、能在哪用，比它内容是什么更重要。
- 转正交维度：从"伪造/篡改token"转到"合法获取他人token"。通过越权接口、日志泄露、WebView钓取、本地存储读取等方式直接拿到别人的合法token——你不需要破解会话机制，只需要偷一把有效钥匙。分析机制无果就转窃取实物。
- 有。refresh token常被忽视：是否长期有效、泄露后能否无限续命、刷新接口是否有越权（用A的refresh拿B的access）。刷新链路的鉴权往往比主接口松。

### API 被限流/风控封了怎么继续
- 先判断封禁维度：是封IP、封账号、封设备指纹、还是封token？分别测试才知道。判据：换IP恢复=封IP；换IP不恢复但换账号恢复=封账号/设备。对症下药，别盲目换IP。
- 上IP池/代理轮换，并把请求频率降到风控阈值以下（慢就是快）。同时看是否有豁免路径——某些接口（H5、老版本、内部）可能不在同一风控策略下。
- 定位风控参数：请求里带的deviceId、指纹串、风控SDK生成的token。这些常是客户端生成的。转向hook风控参数的生成函数，做到"一机一指纹"批量伪造，让每个请求看起来来自不同设备。
- 转正交维度：从"对抗风控做高频攻击"转到"低频精准打击"。很多高价值漏洞（越权、逻辑漏洞、硬编码泄露）根本不需要高频请求——一次正确的越权请求就够了。放弃爆破思路，转向单点逻辑漏洞，风控就失去了打击对象。
- 先侦察风控边界（小规模试探阈值、封禁维度、恢复时间），再设计攻击节奏。把风控当成一个需要先摸清规则的对手，而不是撞上去才反应。

### 请求体整体加密，看不懂在传什么
- 目标是拿到加解密的明文和算法。别在密文上瞎猜。直接hook：在App进程里，加密函数调用前的入参就是明文、解密函数返回的就是明文。定位这两个函数（搜encrypt/decrypt、AES/RSA调用、或在网络发送函数往上回溯），拿到明文一切迎刃而解。
- 两条路：①静态搜加密API调用点（系统crypto库的调用一定存在）；②动态在网络发送函数下断，看密文是谁传进来的、往上回溯到加密点。动态回溯通常比静态搜快，因为发送点很明确。
- 构建自己的加解密工具链：解密看请求(找参数)→篡改明文→用同样算法重新加密→发出。这样你就能对加密接口做完整的参数篡改/越权/注入测试，加密对你透明了。或做成加解密预言机（hook暴露服务）避免自己实现。
- 转正交维度：不逆算法，用"加解密预言机"。hook 出encrypt/decrypt两个函数供外部调用，你的fuzz工具：明文→调encrypt得密文→发送；收到密文→调decrypt看结果。让客户端做你的加解密引擎，完全不碰算法本身。
- 注意加密和签名是两回事：加密解决"看不见"，签名解决"改不了"。解密看到参数后若还有独立签名，回到签名机制处理。两个机制常独立，逐个拆。

### 业务逻辑漏洞（支付/优惠/积分）怎么系统找
- 盯住"金额/数量/状态"这三类参数在客户端和服务端的信任边界。经典打法：①金额篡改（改支付金额、单价为负/为0/小数溢出）；②数量篡改（负数、超大数、越界）；③订单状态跳变（跳过支付直接置为已付）；④优惠叠加/重复使用。判据：服务端是否二次校验，还是信了客户端传的值。
- 不是。转攻"计算过程"而非"最终结果"：改单价而非总价、改折扣率、改积分抵扣比例、改数量让服务端自己算错。服务端常只校验总金额但信任了参与计算的中间参数。攻击计算链的输入，而非输出。
- 攻"并发"和"时序"：同一张券并发提交多次（竞态，条件竞争绕过一次性校验）、先下单锁券再取消订单但券已消耗回退异常、退款后积分不回收。并发和状态回退是逻辑漏洞的重灾区，单线程测不出来，要并发压。
- 转正交维度：从"篡改交易参数"转到"篡改支付回调/凭证"。第三方支付的异步通知回调是否验签、支付结果凭证能否伪造/重放、订单和支付单的绑定是否可错配（用一笔小额支付的成功回调去核销一笔大额订单）。回调链路常比下单链路校验松。
- 有：退款逻辑（多退、重复退、退到他人账户）、跨业务的额度共享（一个额度多处消费的竞态）、以及测试商品/内部价接口泄露。逻辑漏洞的本质是"业务规则的边界没在服务端兜住"，顺着钱和状态流走一遍必有缝。

### 从客户端反推隐藏/内部API
- 三个来源：①客户端代码里出现但正常流程不会走的接口（debug、admin、内测功能）；②接口路径规律外推（/api/v1/user → 试 /api/v1/admin、/internal/、/api/v2/）；③接口文档泄露（swagger、api-docs、js里的接口map）。客户端里"提到但没用"的接口最值得试。
- 用真实的命名习惯而非乱猜：从已知接口提取命名风格（下划线还是驼峰、版本号格式、动词习惯），按同样风格构造。同时区分404（不存在）和403/401（存在但没权限）——后者是金矿，说明接口在但你没权限，转越权。
- 这正是内部接口的信号。转攻鉴权：换更高权限的token、加内部标识头（X-Internal、来源IP伪造头）、试无鉴权的兄弟接口。内部接口常假设"只有内网/内部客户端会调"从而鉴权很弱。
- 转正交维度：从"猜接口"转到"让服务端告诉你接口"。找信息泄露入口——报错栈、GraphQL的introspection（若用GraphQL，一次自省拿到全部schema和接口）、健康检查/actuator类端点、以及不同端（PC、H5、合作方SDK）暴露的接口差集。换个客户端可能暴露App里没有的接口。
- 按危害预期排：带admin/manage/internal/export/config字样的优先；数据导出、用户管理、配置修改类优先。这些一旦无鉴权就是重大突破。

### 接口版本回退/老接口攻击
- 老接口是移动端的经典软肋——为了兼容老App，后端常保留旧版接口且不敢下线，安全加固却没跟上。方法：把请求路径里的版本号往下降（/v3/ → /v2/ → /v1/），或去掉版本号，看老接口是否仍活、鉴权是否更松。
- 从多个来源拼：历史APK版本（下载旧版包，逆出它当年的接口）、web archive里的旧文档、以及直接枚举版本号。旧版客户端往往用明文、弱签名、无某些新校验——用旧客户端的调用方式打新后端。
- 找新老接口的"能力差集和校验差集"：同一功能新接口加了越权校验、老接口没加；新接口加了参数签名、老接口只要token。用老接口做新接口做不了的越权/篡改。差异本身就是漏洞。
- 转正交维度：从"版本回退"转到"端差异"。同一后端服务的不同客户端（安卓/iOS/H5/小程序/PC/开放平台）对接口的鉴权实现可能不一致。找"某个端能调而这个端被拦"的接口，用弱端的调用方式打。版本是一个维度，客户端类型是另一个正交维度。
- 建立"接口版本×客户端类型"矩阵，对同一功能在所有版本、所有端上各测一遍鉴权强度。安全性取决于最弱的那个组合，而防守方几乎不可能把所有组合都加固到位。

### debug/测试环境/内测开关泄露
- 静态搜debug/test/dev/beta/staging关键字、搜被注释或条件关闭的测试域名、搜隐藏的调试菜单开关。很多App把测试环境地址、调试开关、mock数据留在了发布包里。判据：是否存在非生产的域名或可开启的调试功能。
- 打，但先评估：测试环境常常①无WAF/无风控；②用弱口令/默认账号；③数据是脱敏不彻底的真实数据；④开着各种调试接口。它是同一套代码的"裸奔版"。但注意测试环境的数据真实性和授权边界，别打到无关系统。
- 开启后常暴露：环境切换、接口日志、mock登录、跳过校验的后门。这些是开发留的便利后门，可能让你直接切到测试后端、看到明文请求、甚至免鉴权登录。想办法触发这个开关（改配置、hook开关判断为真）。
- 转正交维度：从"找非生产环境"转到"找生产环境的调试残留"。生产接口是否开着详细报错（stacktrace泄露）、是否有actuator/监控端点、是否有未关闭的接口文档、日志里是否打了敏感信息。生产环境的"调试没关干净"和"存在测试环境"是两条正交的信息泄露线。
- 看两者的关联：是否共用数据库/缓存/账号体系、测试环境拿到的密钥/token是否在生产也有效、测试环境的漏洞（如SSRF、命令执行）能否横向到生产网络。测试环境常是打进生产内网的跳板。

### App级签名校验挡住重打包
- 确认是签名校验（App校验自己的签名指纹）。绕过分两层：①找到校验函数patch掉（但校验可能在native、可能多点）；②用不改包的注入方式避开重打包（如系统层注入、frida server而非gadget）。先判断你是否非重打包不可——很多时候用运行时注入就不用改包，也就不触发签名校验。
- 定位校验点：搜getPackageInfo、signatures、证书指纹常量的比对。校验逻辑本质是"实际签名==内置期望值"，hook/patch让它恒真。注意可能有多个校验点和native校验，要trace全。
- 转正交维度：从"改包后骗过校验"转到"不改包"。用不修改APK文件的技术达成同样目的——磁盘上文件原封不动，只在运行时内存里注入/hook。签名和完整性校验查的是磁盘文件，运行时内存注入它查不到。
- 退到不进程内的路线：纯静态还原关键算法（不运行App）+ 直接打API面。签名校验、完整性校验、反调试都是"客户端自我保护"，全部作用于"运行这个客户端"这件事上。你只要拿到算法和接口就绕开客户端，这些防护对你归零。
- 重打包会连锁触发签名校验+完整性校验两个绕过任务，是重投入。只有当你需要"分发一个改造版给自动化/队友长期用"时才值得。临时打点，优先选不改包的运行时方案。

### 运行时从内存提取密钥/明文
- 核心思路：在key"必然以明文出现"的瞬间截获它。密钥无论怎么保护，加解密执行时必须还原成明文喂给crypto运算。方法：hook系统crypto API（几乎所有加密最终调系统库），在它被调用时dump传入的key和data。系统库是所有加密的收口，防不住。
- 转向内存搜索/dump：在加密操作前后dump进程内存，用已知的密文/明文对做差比对定位key所在内存区域；或对疑似key的内存区下访问断点，看谁在用它。自研算法逃不过"数据要进内存被读写"。
- 转向"离线内存快照"：想办法拿到进程的内存转储（core dump、模拟器内存快照），在离线快照里静态搜索密钥特征（高熵字符串、已知格式的key）。离线分析不触发运行时反调试。改变"何时取内存"。
- 转正交维度：不找"key这个静态对象"，而找"key被使用的那个函数"。在crypto运算函数（而非key变量）处hook，此刻key必然已被拼好还原为可用形态。从"找存储的密钥"转到"截使用中的密钥"。
- 确认它是长期key还是会话临时key。会话key只对当前会话有效，你需要的可能是那个能派生所有会话key的主密钥或算法。若是临时key，回头hook它的生成函数才是根。

### WebSocket/长连接/私有协议怎么分析
- 先确认协议类型：抓全流量pcap看端口和握手特征（WebSocket有升级握手，私有TCP没有）。WebSocket over TLS 可用支持WS的抓包工具或hook上层frame。私有二进制协议则必须hook客户端的收发函数拿明文。判据：是文本帧还是二进制、是否再套一层加密。
- 是protobuf就找proto定义（客户端里常带.proto或可从代码还原字段结构），或用protobuf解码工具盲解出字段。是再套加密就回到hook加解密函数。私有协议的关键是拿到"编解码"这一层，通常在客户端有明确的序列化/反序列化函数。
- 在收发函数处hook实现"运行时中间人"：拦截outgoing frame改内容再发、拦截incoming frame改内容再交给App。这比网络层MITM更强，因为你在加密之内、协议之内操作。用它测越权、注入、逻辑绕过。
- 转正交维度：从"啃长连接"转到"找它的HTTP兄弟接口"。核心业务除了长连接推送，登录/下单/查询等关键操作往往仍走HTTP接口（长连接多用于消息/实时推送）。先把HTTP面打透，长连接留到最后。别被最难的协议绊住整个评估。
- 有：连接建立时的鉴权是否只在握手做一次（之后不再校验，劫持连接即劫持身份）、消息是否可越权投递给他人、服务端推送是否可被伪造。长连接的"一次鉴权长期信任"模型是它特有的弱点。

### 没有账号/未登录态怎么打开局面
- 先枚举未登录可达的攻击面：注册接口、登录接口、找回密码、游客/未登录可访问的接口、以及静态资源和公开API。很多接口在未登录态就能打（信息泄露、越权、注入），根本不需要账号。先把"匿名可达面"摸清。
- 找注册的旁路：H5端/小程序端注册是否更宽松、老版本注册接口是否无需某些校验、第三方登录（微信/apple登录）是否能绕过手机号注册。同一账号体系常有多个注册入口，门槛不一。
- 转正交维度：从"需要认证的攻击面"转到"认证机制本身"。把登录/注册/找回流程当作攻击目标而非门槛——短信验证码逻辑漏洞、密码找回逻辑漏洞、用户枚举、OAuth逻辑漏洞。攻破认证流程既能拿账号，本身也是高危漏洞。从"用账号打业务"转到"打认证拿账号"。
- 转向"横向借身份"：第三方登录的逻辑漏洞（token混用、绑定劫持）、或从其他合法渠道拿到测试凭据。以及看是否有开放注册的测试环境。始终在授权范围内操作。
- 立刻转越权——用这个账号试水平越权(看别人数据)和垂直越权(调管理接口)。一个普通账号是撬动整个系统的支点，它让你能带鉴权访问几乎所有接口，从而系统性测越权和逻辑漏洞。

### 攻击面优先级：客户端 vs API vs 服务端组件
- 按"投入产出比"排，通常：API面 > 服务端组件 > 深度客户端逆向。因为高危漏洞（越权、逻辑漏洞、注入、未授权）大多在API/服务端，而深度逆向（脱壳、绕VMP）投入大、产出常只是"拿到算法"这个中间品。策略：轻量逆向拿到接口和签名 → 主力打API → 逆向只在API需要时按需深入。
- 当①核心资产就在客户端（硬编码高价值密钥、本地敏感数据）；②不逆出算法就完全无法和API对话（全加密全签名且无预言机可用）；③目标本身就是评估客户端安全性。否则逆向是手段不是目的。
- 该。从"应用层API逻辑"转到"服务端基础设施"：接口背后的中间件、上传功能导致的文件解析/SSRF、接口触发的服务端组件（如导出用了某解析库、图片处理用了某组件）。App的接口是打到服务端组件的入口，逻辑打不动就打技术漏洞。
- 转正交维度：跳出"这一个App"，转到"这个后端的其他暴露面"。同一后端服务通常还被web端、开放平台、合作方对接、内部系统调用。攻击面的边界是"这套后端系统"，不是"这个移动App"。资产测绘找出关联域名/系统，从最薄弱的入口进。
- 每突破一个信息点就重排。拿到硬编码云key→云资产优先；拿到一个越权→深挖越权面；发现测试环境→转打测试环境。红队的优先级是随情报滚动更新的，不是开局定死。始终把资源压在"当前已知信息里最可能一击致命的那条线"。

### 第三方SDK成为突破口
- 算，而且常是"防守方管不到"的软肋。先清点SDK清单和版本（静态可提取包名/类名/版本）。判据：是否有已知漏洞版本、是否暴露组件、是否有自己的鉴权和接口。SDK是别人写的代码跑在目标里，主程序再安全也兜不住SDK的洞。
- 确认版本命中后，看该漏洞的触发路径在目标App里是否可达（是否用了漏洞功能、入口是否可控）。常见SDK漏洞：反序列化、任意文件读写、暴露的service/provider、WebView相关。可达即可打。
- 把SDK的后端当独立目标：它有自己的鉴权、自己的API、常和主业务共享用户身份。SDK后端的安全水平参差不齐，可能存在越权读消息、越权发消息、信息泄露。抓SDK的独立流量单独分析。
- 转正交维度：从"SDK漏洞"转到"SDK配置错误"。开发者集成SDK时的错配才是重灾区——把应密的SDK secret硬编码、给SDK过大权限、SDK的回调/白名单配错、推送SDK可被任意推送。漏洞不在SDK代码而在集成方式。
- 延伸到"供应链视角"：同一SDK被大量App使用，一个SDK的通用错配模式可批量复用。以及SDK上报的数据流（统计SDK可能把敏感信息带出去、可被劫持）。第三方SDK是攻击面里最容易被防守方忽视的一环。

### 客户端做的校验，服务端信不信
- 默认全部可绕，直到证明服务端也校验了。核心原则：客户端校验只是UX，不是安全边界。方法：绕过客户端（直接构造请求，不经过App的校验代码），把客户端拦下来的非法值直接发给服务端，看服务端是否接受。判据：服务端是否独立校验。
- 直接在API层构造请求（用抓到的合法请求做模板），完全不经过App界面。客户端的所有前端校验(禁用按钮、格式限制、金额锁定)在直接发包时统统失效。这是移动/前端安全测试的基本功：永远在流量层测，不在UI层测。
- 优先级：①涉及金额/权限/身份的校验（绕过=越权或薅钱）；②格式/长度校验（绕过=注入的前置）；③业务状态校验（绕过=逻辑漏洞）。凡是"客户端说你不能这么做"的地方，都值得在服务端验一遍它是不是真不能。
- 转正交维度：从"客户端做了服务端没做"转到"客户端和服务端理解不一致"。两端对同一数据的解析/校验规则若有差异（如客户端按A规则、服务端按B规则），中间的差集就是漏洞——参数污染、类型混淆、编码差异、截断差异。不是"谁没校验"，而是"两边校验得不一样"。
- 对每一个客户端限制，都问一句"如果我不通过客户端、直接发这个非法值，服务端会怎样"。把这变成条件反射。移动端和H5的绝大多数漏洞，根源都是"信任了不该信任的客户端"。

### OAuth/第三方登录的逻辑漏洞
- 盯授权码/token的流转和绑定环节。经典点：①第三方返回的code/token在服务端换取用户信息时，绑定关系是否可被劫持；②redirect_uri是否校验严格（可控则劫持授权码）；③第三方的openid/unionid是否被信任为身份而缺乏二次校验。判据：能否用一个第三方身份登录/绑定到另一个业务账号。
- 测绑定流程：登录态下绑定第三方账号时，绑定的目标账号id是否可篡改（把攻击者的第三方号绑到受害者账号，或反之）。以及登录时若第三方号未注册是否自动创建/自动关联到已有账号，关联逻辑常有缺陷。
- 转向"token混用/跨端"：一个第三方的access token能否被用到其他不该用的地方、不同App共用第三方appid时token能否跨App使用、id_token的签名和受众(aud)是否被校验。OAuth的信任错配常在"token被用在了非预期的接收方"。
- 转正交维度：从"OAuth协议逻辑"转到"OAuth之后的会话"。第三方登录成功后，业务系统自己签发的会话token/绑定逻辑才是薄弱点——第三方把身份认证做对了，但业务系统接住这个身份时可能出错（越权绑定、会话固定、身份混淆）。攻击点从协议本身转到"业务系统如何消费认证结果"。
- 看它能否"零交互接管账号"或"批量接管"。授权码/绑定劫持类若能诱导一次点击就接管，是高危；若能通过openid可预测/可枚举批量登录他人账号，是极危。第三方登录漏洞往往一击就是完整账号接管。

### 移动接口的注入类漏洞
- 移动API的注入面和web一样，但常被忽视因为参数藏在加密body里。前提：先解密看到明文参数。然后对每个参数常规测：SQLi(报错/布尔/时间盲注)、NoSQL注入、命令注入、SSTI。移动后端也是普通后端，参数进了SQL/命令/模板照样能注。判据：注入特征payload是否引发异常/延时/数据变化。
- 用加解密/签名预言机的能力：解密→改参数注入payload→重新加密→重算签名(或用预言机)→发送。加密签名只是让注入测试多一道手续，不改变注入本身的存在性。很多人因为"改不了参数"就放弃注入测试，恰恰漏了这块——防守方也常以为加密了就没注入。
- 优先测：搜索/筛选/排序参数(直接进SQL的orderby/where)、导出/报表接口、老接口(常无参数化)、以及拼接进后端命令的参数(文件名、路径)。移动端的搜索和列表接口是SQLi高发区。
- 转正交维度：从"注入用户输入的参数"转到"注入被信任的header/元数据"。移动接口常把设备信息、版本号、来源等放在header里且服务端不设防地记录/查询它们(如把User-Agent、deviceId拼进日志SQL或用于查询)。防守的注意力都在业务参数上，元数据字段是盲区。
- 评估注入位置能触达什么：数据库注入→拖库/写文件/提权；命令注入→直接RCE到服务端；SSTI→常也是RCE。移动接口的注入一旦成立，就从"App漏洞"升级成了"服务端沦陷"的入口，全力往深处打。

### 文件上传接口的攻击
- 上传是移动端常见的高危面。先摸清：上传到哪(自建存储还是云OSS)、服务端如何校验(类型、后缀、内容)、上传后文件如何被访问和处理。判据：能否上传非预期类型、能否控制存储路径、上传的文件是否会被服务端解析。分"传上去"和"能利用"两步。
- 常规绕过组合拳：改后缀/大小写、改Content-Type、加图片头做多语言文件、利用解析漏洞(某些中间件的解析特性)、双扩展名、路径穿越改存储位置。判据：先看校验在客户端还是服务端(客户端校验直接绕)，服务端校验再逐个试绕过点。
- 转攻其他上传危害：①路径穿越覆盖已有文件(覆盖配置/他人文件)；②XSS(上传html/svg被浏览器解析)；③服务端处理时的漏洞(图片处理组件的解析漏洞、SSRF via 远程图片url)；④越权访问他人上传的文件。上传的危害不止webshell。
- 转正交维度：从"上传文件内容"转到"上传引发的服务端行为"。比如上传时传的是一个url让服务端去拉取(SSRF)、上传后触发的转码/预览/病毒扫描(可能有组件漏洞)、或上传接口本身的越权(传到别人的空间)。攻击点从"文件本身"转到"服务端处理文件的过程"。
- 排序：可执行目录传shell=RCE(最高)；路径穿越覆盖关键文件≈RCE或权限提升；触发服务端组件漏洞=RCE；存储型XSS/越权读文件=中危。先判断能否落到代码执行，不能再退而求其次拿信息泄露/XSS。

### GraphQL/新式API的攻击面
- GraphQL的最大礼物是introspection(自省)。先试自省查询能否拿到完整schema——一次请求就得到所有类型、字段、query、mutation，等于拿到全部接口文档。判据：自省是否开启。开着就等于目标把接口地图送给你了，重点找敏感query/mutation。
- 转向字段爆破和错误信息利用：GraphQL的报错常提示"你是不是想要字段X"(did you mean)，可据此逐步猜出schema；或从客户端代码里提取它实际用的query。自省关了不代表接口没了，只是地图要自己拼。
- ①越权：GraphQL常在字段级鉴权上出错，某个字段忘了加权限就能查到敏感数据；②嵌套查询DoS(深度嵌套耗尽资源)；③批量查询绕过限流(一个请求打包多个操作绕过频率限制，可用于爆破验证码/枚举);④mutation的越权(改别人数据)。字段级越权是GraphQL的头号问题。
- 转正交维度：利用GraphQL的"聚合"特性做别的API做不到的事——用别名/批量在一个请求里发起大量操作绕过基于请求数的限流，把GraphQL当成绕过速率限制的工具去打其他漏洞(爆破、枚举)。从"打GraphQL本身"转到"用GraphQL特性打别的面"。
- 开局三连：试自省(拿schema)→翻schema找敏感mutation(改密码/改角色/转账类)和敏感query(查用户/查配置)→挑一个测字段级越权。GraphQL把攻击面结构化地暴露了，比REST更容易系统性梳理,善用这个特点。

## 通信协议与加密还原

### 拿到一个陌生 App，先流量还是先静态
- 先抓包定性、再静态定位。流量是"事实",能立刻告诉你:走不走 HTTP、有没有 TLS、body 是明文/base64/密文、有没有 sign/ts/nonce 这类风控字段。不要一上来扎进反编译海里,那样容易在几万个类里迷路。判据:抓 5~10 个典型请求(登录、列表、下单),看请求体形态,先形成"这是什么形态的协议"的假设,再带着问题去逆向。
- 三看:看长度是否 16 字节整数倍(对称分组密码嫌疑)、看字符集(纯 base64/hex/还是二进制)、看是否有固定头部魔数。base64 先 decode 一层看是否出结构;定长且高熵→AES/SM4;开头有 30 82 之类→ASN.1/RSA/证书。
- 不要通读,做"关键字驱动搜索":搜 sign/encrypt/AES/doFinal/getBytes/Cipher、搜请求 URL 里的路径字符串、搜 Content-Type。字符串常量是逆向界的路标,顺着字符串交叉引用往上找到组装请求的那一层。
- 转向"这不是标准 HTTP 代理流量"的假设维度。可能它走了非 HTTP 的自定义 TCP、走了 QUIC/UDP、或做了代理逃逸(不读系统代理)。改用透明网关抓(iptables 重定向 / VPN 模式抓包工具)在链路层截,而不是应用层代理层截。
- 说明是自定义二进制协议,转到"协议结构还原"子任务:先按 TCP 流分帧,找长度字段(分包粘包边界),再猜 TLV 结构,同时静态里搜 socket/OutputStream/ByteBuffer 定位打包函数。
- 判据是"关键逻辑是否可读"。如果反编译出来是清晰 Java、关键函数一眼能读→继续静态,成本最低。如果混淆严重/在 so 里/白盒→别硬啃,切动态 hook 直接在运行时抓明文与密钥,用时间换可读性。

### HTTPS 抓包被证书固定(SSL Pinning)挡住
- 先确认是不是 Pinning(报 SSL handshake / cert 校验失败,而非业务错误)。破法按成本排序:先试通用绕过脚本(Frida 的 universal unpinning)覆盖 OkHttp/TrustManager/常见框架;不行再定位具体校验点单点 hook。
- 说明 Pinning 在非常规层:可能在 native so 里做证书比对、用了 BoringSSL 自校验、或校验响应而非握手。转到 so 层,hook SSL_CTX_set_custom_verify / SSL_get_verify_result 这类底层函数,或直接 patch 校验返回值。
- 这是关键转向:如果服务端要求客户端证书,单纯绕过服务端证书校验没用,你缺客户端证书。转到"提取客户端证书/私钥"维度——从 apk 资源、assets、加密的 p12/bks 里找,或运行时 hook KeyStore/PrivateKey 拿到密钥材料。
- 别去爆破密码,去 hook 加载点。App 自己一定要用明文密码去 load,hook KeyStore.load(InputStream, char[]) 直接读第二个参数,或 hook 生成 SSLContext 的地方拿到已初始化好的对象。
- 转向平台正交维度:iOS 上优先用越狱 + SSL Kill Switch 类工具,或用 objection 的 pinning bypass;实在不越狱就上 MITM + 描述文件信任 + 二进制层 hook。iOS 的 pinning 常在 NSURLSession delegate 的 didReceiveChallenge 里,定位这个回调。
- 退到"不解密链路、只在端点取明文"这个正交思路:放弃在传输层看明文,改为 hook App 内部的加密函数入口(参数就是明文),或 hook 响应解密函数出口。你要的是明文语义,不一定非要在网络层拿。

### 抓到流量但 body 整体加密,找不到加密入口
- 用"明文关键字反查"。你知道某个明文参数值(比如你输入的手机号/用户名),在运行时 hook 常见编码/加密入口(getBytes、String→byte、Cipher.doFinal、Base64.encode),在栈里搜这个明文出现的调用,顺着调用栈就能定位到打包函数。
- 加过滤:按数据长度、按调用前后的 URL、按线程、按是否包含你的标记明文过滤。或者反向从网络发送点 hook(OkHttp Interceptor / write(byte[]))拿到密文,再用密文反查是哪次 doFinal 产出的。
- 别逆算法,做"函数级 RPC":直接 hook 这个函数暴露成主动调用接口,输入明文得密文、输入密文得明文。你把 App 当加解密黑盒 oracle 用,绕开算法细节。
- 转向"响应端"这个正交入口。请求加密函数难找时,响应解密函数往往更好抓——因为解密后马上要被 JSON 解析、要 setText 显示。hook JSON 解析入口(fromJson/JSONObject 构造)或 UI 渲染点,反查解密函数,再顺着对称性推请求加密。
- 转 so 层:用 hook 记录 JNI 边界(RegisterNatives 拿到 native 函数地址),对进出 native 的 byte[] 做打印,先不管 so 内部怎么算,先确认明密文在 JNI 边界的形态,把黑盒边界缩到 native 入口。
- 有——如果目标只是"发一个特定加密请求打某接口",用 App 自己当加密器:通过 hook 让 App 用你控制的明文走一遍正常发包流程,截获它产出的合法密文报文,直接拿去重放/改造,完全不还原算法。

### 判断用了什么加密算法
- 看特征常量。AES 有 S-box / Rijndael 常量表、SHA-256 有 K 常量、MD5 有魔数 0x67452301、SM4 有固定 CK/FK。反编译里搜这些常量表能秒判算法。分组长度 16→AES/SM4,8→DES/3DES。
- 直接读 getInstance 的字符串参数,"AES/CBC/PKCS5Padding"这类一目了然。重点抓 IV 来源:是固定的、随机每次拼在密文头、还是由 key 派生。IV 处理错了重放/构造都会失败。
- 转动态:hook Cipher.getInstance 打印实际 transformation 字符串、hook init 打印 key 和 IV 的 byte[]。运行时一切都是明的,别跟静态里的字符串拼接较劲。
- 常见坑排查:字符编码(UTF-8 vs GBK)、key 是直接用还是先 hash/截断、IV 是否前置、有没有先 gzip 再加密、base64 是标准还是 URL-safe、末尾有没有换行。逐个变量固定,拿 App 实测的一组明密文当"金标准"对齐。
- 转"魔改验证"维度:很多 App 会魔改 S-box、改轮数、在标准算法前后加异或/字节置换。别再假设标准库,回到反编译逐个比对轮函数常量,或干脆放弃复现改用前面说的 RPC 黑盒调用。
- 转到国密专用工具/库(gmssl / bouncycastle 国密扩展)。SM4 用法类比 AES,SM2 是非对称类比 ECC(注意 C1C2C3 vs C1C3C2 密文排列顺序,这是最常踩的坑)。

### 硬编码密钥定位
- 顺着 Cipher.init 的第二个参数往回追。key 常见藏身:字符串常量、strings.xml/资源文件、assets、拼接出来的、从 native getKey() 拿的。先在反编译里对 SecretKeySpec 的构造做交叉引用,90% 能追到源头。
- 别手算,动态 hook SecretKeySpec 构造函数直接打印最终 key 的 byte[]。不管它怎么拼、怎么变换,到构造密钥对象那一刻一定是完整明文 key。
- 说明是动态密钥,不是硬编码。转向"密钥来源"分析:可能是设备指纹派生、服务端下发、或一次一密的密钥协商。这时找单一硬编码 key 是错的方向,得去还原密钥生成/协商逻辑(见密钥协商专条)。
- 转动态:hook 那个 native 函数的返回值,或 hook JNI 边界拿返回的 jbyteArray。so 混淆再狠,它总要把 key 交给上层 Java 的 Cipher,在 JNI 交接处拦最省事。
- 关键转向:遇到白盒(WBC),key 被融进查表运算里,不存在可提取的 key。停止找 key,改为把整个白盒加解密函数当黑盒 RPC 调用,或提取白盒表 + 逆向查表逻辑(成本高,优先 RPC)。
- 说明是多层加密/编码嵌套。转"分层剥洋葱"策略:每解一层就重新判形态(是不是又一层 base64、是不是 gzip 魔数 1f8b、是不是又一段密文),一层层剥,别指望一步到位。

### Frida attach 不上 / 被反调试
- 先定位它检测的是什么。常见:检测 frida-server 端口/进程名、检测 /proc/self/maps 里的 frida、检测 TracerPid、ptrace 自附加。对症下药:改 frida-server 名字和端口、用 gadget 注入方式、hook 掉检测函数的返回。
- 上 hook maps 读取/字符串比对,把含 "frida"/"gum" 的行过滤掉;或者用无端口的注入方式(把 gadget 打进 apk 重打包)避开网络特征扫描。
- 转向"更底层的运行时"维度:用魔改内核/LSPosed/Zygisk 类框架从系统层隐藏,或用模拟器/unidbg 把目标 so 拉出来在受控环境跑,彻底脱离 App 的反调试自检环境。
- 先过 root 检测再谈 hook:hook File.exists 屏蔽 su/magisk 路径、hook 常见 RootBeer 类库返回 false、用 Zygisk-denylist/隐藏面具。启动都进不去时,root 隐藏优先级高于一切。
- 战略转向"静态优先":如果动态环境成本失控,退回纯静态逆向 + unidbg 补环境模拟执行关键函数。别在环境泥潭里无限投入,把能静态解决的先解决。
- 转注入方式:放弃重打包,改用运行时注入(ptrace 注入 gadget / LSPosed 模块),不修改 apk 本体就绕过签名和完整性校验。校验的是文件,你不动文件。

### 抓不到包——不是 HTTP 协议
- 假设它用了非 HTTP 传输。先在设备上看连接:netstat/ss 看 App 建了哪些 TCP/UDP 连接、连的什么端口。443 以外的怪端口、UDP 连接都提示自定义协议或 QUIC。
- 长连接 + 自定义端口 → 很可能是自建长连(IM/推送/RPC)。转"二进制协议还原":抓这条流的原始字节,分析分帧,同时静态搜 Socket/Netty/mars/自研网络库定位编解码器。
- QUIC 本身加密抓了也是密文,别在链路层死磕。转到端点 hook:hook App 的网络发送函数(sendto / 网络库的 write)在加密前/解密后取明文,QUIC 的加密对你透明。
- 转"数据溯源"法:从你知道的明文字段(用户名)出发 hook 编码入口,顺调用栈往下走到最终的字节写出点,不管中间叫什么名字,终点一定是某个 write(byte[])。
- 转向系统调用层:用 strace/ltrace 或 eBPF 在 syscall 层抓 connect/sendto/write,绕过应用层一切封装。系统调用是最后一道能观测的边界,App 逃不掉。
- 做差分分析:发多次相同操作对比字节差异(哪些字节变、哪些不变),变化的往往是序号/时间戳/随机数,不变的是协议头/魔数/命令字。用行为差分反推字段语义。

### protobuf 无 .proto 文件还原
- 先用 protobuf 的自描述性硬解:protoc --decode_raw 或在线 raw decoder,能解出 field number + wire type + value 的骨架。这一步不需要 .proto,先拿到结构轮廓。
- 结合已知语义对齐:你知道请求里有手机号/金额,在 raw 结果里按值匹配(手机号会是 string,金额是 int),给每个 field number 起名,逐步重建语义化的 .proto。
- 从 App 里提取现成的 descriptor。很多 App 打包时带了 protobuf 的 FileDescriptor(反射注册用),在反编译里搜生成的 protobuf 类或 .proto 的 descriptor 字节,直接还原出完整定义。
- protobuf 里的 bytes 字段很可能又是一段密文或嵌套 message。转"分层判形态":对每个 bytes 字段单独判(是嵌套 pb、是密文、还是原始二进制),嵌套 pb 就继续 decode_raw 递归。
- 转向假设修正:可能外面还包了一层(加密/压缩/自定义头)。先剥掉头部/解密/gunzip 再 decode;或者它根本不是 protobuf 而是 thrift/flatbuffers/自定义 TLV,回到形态判断重新定性。
- 用还原出的 .proto 生成编解码代码,或直接改 App:hook 序列化前的 message 对象改字段,让 App 自己序列化+加密+签名,你只改语义不碰字节。

### 请求签名 sign 校验绕过 / 复现
- 先还原签名算法:sign 通常是 参数排序拼接 + 盐/key + hash(MD5/HMAC/SM3)。hook 计算 sign 的函数,打印它的输入串和输出,你就知道"拼接规则 + 盐"这两个关键。
- 盐(salt/appsecret)常和 key 一样藏在常量/native/资源里,方法同密钥定位。hook 到最终喂给 hash 的完整字符串是最快的——盐一定在那个串里明文出现。
- 精确对齐:打印 App 真实计算时的原文串,和你自己拼的逐字符 diff,立刻看出哪个字段没算进去、顺序哪不对、有没有 URL 编码差异。以 App 的原文串为唯一真相。
- 转"借刀"思路:hook sign 函数暴露成签名 oracle,你传参数它返回 sign;或让 App 帮你签——用 hook 把你的参数注入到正常请求流程,App 自己签好发出去。省掉复现整个算法。
- 说明签名覆盖了整个加密 body,转向"从加密前动手":不要在密文/签名层挣扎,回到明文层——在 App 加密+签名之前用 hook 修改明文参数对象,后续加密和签名都是 App 自动做,天然合法。这是攻加密+签名双保险接口的通用打法。
- 把 App 做成"签名代理服务":常驻 hook + 一个本地 HTTP 接口,你的 fuzz/越权脚本发明文,App 侧自动加密签名后转发。这样就能用常规 Web 测试工具打这个加密接口了。

### 时间戳 + nonce 防重放
- 大概率是 ts(时间戳)超窗口 + nonce 防重放。先确认:请求里有没有 timestamp、随机 nonce 字段,且它们参与签名。服务端校验 ts 在几分钟窗口内、nonce 不复用。
- 不要重放旧包,要"实时重签":每次发请求前用当前时间生成 ts、生成新 nonce,重新计算签名。也就是把静态重放升级成动态构造。
- 转"先取 challenge 再应答"两步流程:先请求拿到服务端 nonce/challenge,再用它构造应答。逆向要还原的是"challenge→response"的计算关系,而不是找固定值。
- hook 取时间的地方看它用的是本地时间还是服务端下发的基准时间;若是服务端基准,先抓一次时间同步接口拿 offset,构造请求时用"服务端时间"而非本地时间。
- 转向"不重放、走活体"这个正交维度:放弃离线构造,直接把 App 变成实时代理(hook 明文注入),让每个请求都是 App 现场生成的合法请求,ts/nonce/签名全部由 App 实时产生,防重放对你无效。
- 评估这是防护而非可绕点时,调整测试策略:降低并发、串行取 nonce、或聚焦逻辑漏洞(用少量合法请求验证越权/参数篡改),而不是高频 fuzz。识别"这是设计限制"避免在此空耗。

### 加壳 App 脱壳
- 先识别壳类型(看包名/特征 so:常见几家商业壳有指纹)。脱壳按代次:一代壳整体 dex 在内存,用内存 dump 类工具在运行时把 dex 拉出来;高代次抽取壳(方法级抽取)要用主动调用/补 dex 的脱壳机。
- 这是函数抽取壳。转"主动调用脱壳":用 FART/北斗 类框架遍历所有方法触发解密还原,在方法执行前 dump CodeItem 再回填,重组出完整 dex。
- 精准打击:定位到目标类/方法,用 hook 在它被调用、代码已还原到内存那一刻单点 dump,或者干脆不脱壳直接 hook 它的入参出参拿明文。脱壳是手段不是目的。
- 修复 dex 头和引用(用脱壳机自带修复或专用工具),或换个反编译器交叉验证。破损常因 dump 时机不对,换个更晚的 dump 点重来。
- 转 so 层:壳把核心逻辑 native 化了,脱 dex 白费。改逆向 so(IDA/Ghidra)或 hook JNI 边界 / unidbg 模拟执行,战场从 Java 层转到 native 层。
- 转向"环境隔离"维度:用定制 ROM / 特定安卓版本 / 模拟器规避壳的环境自检,或用云真机。壳的反调试常绑定特定检测面,换环境比硬刚检测点快。

### so 层 native 加密逆向
- 先定位入口:看 JNI_OnLoad 里的 RegisterNatives 拿到 native 方法与 so 内地址的映射,直接跳到目标 native 函数,不用在整个 so 里瞎逛。
- 先动态观察再决定要不要细读:hook 这个 native 函数的入参(明文 byte[])和返回(密文),如果输入输出关系稳定,直接当黑盒 RPC 用,根本不用读 so 内部。
- 转反混淆:用符号执行/去平坦化脚本(基于 IDA/Miasm/Triton)还原原始控制流,或用 unicorn/unidbg 直接模拟执行这段代码,黑盒喂输入取输出,绕开静态读混淆的痛苦。
- hook/patch 掉 native 反调试:hook ptrace 让它返回成功、patch 检测分支。或者用 unidbg 在纯模拟环境跑,根本没有真实 ptrace 环境,反调试逻辑自然失效。
- 权衡转向:如果补环境成本超过收益,退回"真机 hook 黑盒调用"——不追求脱离 App 的独立复现,接受"必须有 App 在场"的 RPC 方案。unidbg 适合函数纯净、依赖少的场景,依赖爆炸时及时止损。
- 转 so 脱壳:很多 so 保护是运行时解密代码段,在 so 加载后、函数执行时从内存 dump 出解密后的 so,再拿去静态分析;或直接在解密后的内存里 hook。

### 白盒密码学(WBC)识别与应对
- 白盒特征:超大静态表(几十 KB~MB 的查找表)、密集的字节代换+异或、没有可辨识的独立 key 变量、算法结构像 AES 但塞进了表里。看到"大表 + 查表流水线"基本可判白盒。
- 通常别提。白盒的设计目的就是让 key 不以明文存在,提取需要 DFA/BGE 等专门的白盒攻击,成本极高。红队实战优先级:先把白盒函数当黑盒 RPC 用,满足"能加解密"即可。
- 提取整个白盒实现搬走:把查表数据 + 运算逻辑完整 dump 下来,用 unidbg/unicorn 模拟执行或移植成独立程序。你搬走的是"带表的加密机器",不是 key。
- 转"就地取用"策略:不搬走,在真机上把白盒函数暴露成本地服务(hook + 本地接口),让它待在原生环境里正常跑,你远程调用。绕开搬迁引发的一切环境依赖。
- 做 ROI 判断:白盒差分故障分析确实能出 key,但需要专业密码分析投入。除非目标价值极高且必须离线大规模伪造,否则这条路对红队时间线通常不划算,回到 RPC/黑盒方案。
- 转"协商流程还原"维度:表/参数是服务端下发的,说明有一层密钥/参数分发协议,先还原分发协议拿到当前会话的表,再谈用表。战场从"破表"变成"抓分发"。

### 密钥协商 / 一次一密(DH/ECDH/下发)
- 先分清是"协商"还是"下发"。看有没有握手请求:客户端发公钥/随机数、服务端回公钥/加密的会话密钥→协商(DH/ECDH/RSA 封装)。有个接口直接下发密文 key→服务端下发。抓握手报文定性。
- 你既然在客户端有完全控制权,不用破 DH——hook 协商完成后生成的会话 key(在 KDF 输出/SecretKeySpec 构造处),直接拿到本次会话的对称 key,后续用它解密整段会话流量。
- 需要当时的会话密钥或私钥。若客户端私钥是固定的(RSA 封装场景),提取私钥可解历史流量;若是 ECDH 临时密钥,没当时的中间值就解不了,必须实时 hook。判断清楚再决定能不能"事后解"。
- 顺密钥链往上剥:找解开"下发 key 密文"的那个上层 key(常是硬编码根密钥或设备派生),解出会话 key。层层套娃时,每层都用"hook 解密函数出口"取下一层明文最省事。
- 转向:如果目标是解密/构造而非 MITM,别做中间人。你在客户端是"合法一端",直接用客户端 hook 到的会话密钥操作即可,不需要在协商里插手。MITM 是解决"我不是通信方"时才用的手段。
- 退到最终使用点:不管协商多复杂,业务数据总要用某个 key 过一次 Cipher.doFinal/native 加密函数。在"实际加解密业务数据的那一次调用"处 hook 参数,是密钥协商所有复杂度的最终收敛点。

### 混合应用 / 小程序 / H5 抓包
- 分清层次:H5/小程序的加密逻辑在 JS 里,不在 native。先抓包看请求形态,再去拿 JS 源码——小程序有 wxapkg 包可解包拿到源码,H5 直接看远程 js。战场从二进制逆向变成 JS 逆向。
- 用 JS 反混淆(AST 还原、变量重命名)+ 格式化,再搜 encrypt/sign/CryptoJS 关键字。JS 逆向比 native 友好得多,且能直接在浏览器/node 里调试执行验证。
- 补环境或就地调:补齐 wx 等全局对象的 mock 在 node 里跑,或直接在小程序开发者工具/调试环境里断点 hook,让它在原生环境算,你取值。类比 native 的 RPC 思路。
- 转 JSBridge 边界:hook WebView 的 addJavascriptInterface / JS 调 native 的桥接方法,在桥这一层取明密文。JSBridge 是 H5 和 native 的交接点,加密常发生在跨越它的时候。
- 转 JS 层 hook:直接 hook JS 引擎里的 XMLHttpRequest/fetch/发请求函数,或注入 JS 打印请求前的明文。绕开链路层,在 JS 运行时取数据。
- 同 native 思路收敛到使用点:hook JS 的加密调用(CryptoJS.AES.encrypt 之类)打印 key 和明文,不管 key 怎么来,在调用那一刻是明的。JS 里连断点都不用编译,更方便。

### 设备指纹 / 风控拦截
- 先定性拦截原因:缺设备指纹字段、环境被识别(root/frida/模拟器)、行为异常(频率/无正常前置请求)。看被拦请求缺了哪些正常请求有的 header/字段,风控往往靠一堆环境采集字段。
- 转"指纹生成还原":hook 生成这个字段的函数,它采集了 IMEI/mac/传感器/系统属性等拼成指纹再加密。你需要的是让它生成一个"看起来正常"的指纹,直接用 App 现生成的即可(hook 取值),别自己造。
- 回到环境隐藏维度:先把 root/frida 藏干净(Zygisk 隐藏、去特征),让 App 采集到"干净环境"再生成指纹。指纹是环境的快照,环境脏了指纹就脏了,顺序是先净环境后取指纹。
- 转"行为链补全":别只发目标接口,补齐正常业务前置请求(初始化、埋点、列表),模拟合理时序。风控看的是行为图,不是单点请求。
- 做正交转向判断:如果风控是硬骨头,评估是否改用"活体 App 代理"——让真机上的正常 App 帮你发请求(hook 注入 payload),你的攻击藏在合法环境和合法行为里,风控几乎无从识别。这是对抗强风控最稳的通用退路。
- 摆正目标:风控主要防批量/自动化,做逻辑漏洞验证只需要少量合法请求。用"App 代理 + 手工/低频"方式发几个精心构造的请求验证越权/参数漏洞,完全避开触发风控的高频行为。

### 请求能过但服务端二次校验参数
- 服务端做了业务侧二次校验(金额和商品对不上、ID 不属于当前用户、状态机不允许)。别怀疑加密复现,这是逻辑层。先看错误码语义,区分"技术性拒绝(签名/格式)"和"业务性拒绝(逻辑校验)"。
- 控制变量:先原样重放不改任何参数,若成功→加密链路 OK,失败原因在你改的那个参数触发的业务校验。这一步把"我加密错了"和"服务端不让我改这个"分开。
- 转 Web 逻辑漏洞思路:枚举哪些参数服务端没校验归属(改别人的 order_id、改数量、改状态),做水平/垂直越权测试。加密只是外壳,里面是标准的 Web 越权/逻辑漏洞战场。
- 上"加密代理":把 App 做成本地加解密/签名代理服务,让 Burp/脚本发明文,代理层自动加密签名转发、并把响应解密回明文。这样就能用成熟 Web 测试工具流畅 fuzz 加密接口。
- 追这个关联字段的来源:是客户端算的(那就一起重算)还是上一步接口返回的(那就先走上一步拿到匹配的值)。转"多步业务流"还原,把有依赖的字段按调用链顺序凑齐。
- 转攻击面:换别的接口。同一 App 几十上百个接口,防护强度不均,老接口/内部接口/新上线接口常有薄弱点。用还原好的加密能力去广度扫接口,而不是死磕一个硬点。

### 混淆严重(OLLVM / 控制流平坦化)读不懂
- 先别硬读。评估是否需要"读懂算法"——如果只要输入输出,直接动态 hook/模拟执行黑盒取值,混淆再狠都不影响黑盒行为。读源码是成本最高的路,能不读就不读。
- 用去混淆工具链:符号执行(Triton/Miasm/angr)恢复真实控制流、去除分发器(dispatcher),或用 IDA 插件去平坦化。把混淆后的 CFG 还原成可读的原始逻辑再分析。
- 转动态取字符串:hook 字符串解密函数批量 dump 所有解密后的字符串,或运行时 dump 内存里已解密的字符串表。有了明文字符串,交叉引用的路标就回来了。
- 虚拟化是最硬的,逆 VM 解释器成本极高。战略转向:坚决走黑盒——unidbg/真机 hook 让被虚拟化的函数正常执行,你只取输入输出。逆 VM 只在万不得已(必须完全还原且无法执行)时做。
- 缩小范围 + 换执行式模拟:只对关键小函数做符号执行,大范围用 unicorn 具体值模拟(concrete execution)喂真实输入跑一遍拿结果,避免路径爆炸。混合具体+符号比纯符号实用。
- 及时止损转黑盒:承认"读懂"这条路不划算,回到 hook 黑盒 RPC 满足实战需求。红队目标是打通攻击链,不是发表逆向论文,能用即可。

### hook 到明文但只在特定时机 / 不稳定
- 排查触发条件:是不是多进程(hook 错了进程)、是不是多个重载函数只 hook 了一个、是不是时机太早函数还没加载。先确认 hook 到的是不是真正跑业务的那个进程和那个方法。
- 转多进程注入:让 hook 框架 spawn 时注入所有进程或指定目标进程,用进程名过滤。App 常把网络/加密放独立进程,hook 主进程当然打不到。
- 枚举所有重载都 hook,或 hook 更底层的收敛点(所有重载最后都会调的那个基础函数)。往调用链下游找唯一必经之路,比在上游追多个分叉稳。
- 改用 spawn 模式(挂起启动、注入完成再放行)而不是 attach 模式,确保 hook 先于目标代码执行。attach 慢一步就漏早期调用。
- 减少侵入:hook 里别做重操作(避免大量日志/阻塞),只读不改;或换更轻的观测方式(内存断点/采样)。若 App 检测到 hook 副作用,回到反调试隐藏维度。
- 转正交观测手段:改用内存扫描(在密文发送前扫内存找明文残留)、或 core dump 后离线分析、或 eBPF 在 syscall 层观测。hook 不是唯一的运行时观测方式,换一种观测面。

### 请求和响应都加密都要还原
- 先搞响应解密——因为解密后的数据马上要被 JSON 解析/展示,更好定位(hook UI 或 JSON 入口反查)。而且请求加密和响应解密常用同一套 key/算法,搞定一边另一边基本白送。
- 分别处理:很多 App 请求用一套(可能含非对称封装 key)、响应用对称。分别 hook 两个方向的 Cipher 调用,记录各自的算法/key/IV。别假设两边一定对称。
- 搭双向加解密代理:请求方向明文→加密→发,响应方向密文→解密→给你。用 App 的 hook 能力或复现的算法实现这个代理,你就得到一个"明文视角"的目标 App。
- 转 hook 更下游:在它验签通过后、真正解析业务数据的地方 hook;或 hook 验签函数让它恒真,让流程往下走到解密后的明文。跟着数据流找"已是明文"的那一刻。
- 按需简化:验单个漏洞时,手工解一次响应看结果、手工加密一次请求发出去即可,不必工程化。工程化代理是为大量测试准备的,小规模验证别过度投入。
- 分层剥:整体解密拿到 JSON 后,对可疑字段单独判形态再解。多层加密常见于敏感字段(密码/支付),外层会话加密 + 内层字段加密,逐层处理。

### 决策:纯静态逆 vs 动态 hook vs RPC/unidbg
- 按"目标 + 可读性 + 是否需要离线"三维决策。只要输入输出且能带 App→动态 hook RPC(最快)。必须离线批量且函数纯净→unidbg。必须完全理解算法(写报告/无法执行)→静态逆。默认从 hook 起步,成本最低。
- 先花 10 分钟侦察:反编译看关键函数可读性(清晰 Java?混淆?native?)、看是否有反调试(能不能 hook)、看需求(要不要脱离设备)。侦察结果直接映射到三条路之一,别盲选。
- 及时切 unidbg:把关键 so 函数拉进 unidbg 模拟,补最小环境,得到脱离设备的高速加解密。判据是"是否需要脱离 App 且高吞吐",满足就值得付补环境的成本。
- 回切 hook RPC:承认这个函数依赖太重不适合模拟,退回真机 hook 黑盒调用,接受"带 App"的代价。三条路要能来回切,发现此路成本失控就换,不要沉没成本绑架。
- 反思攻击目标本身:也许根本不需要还原这个加密。重新看目标——如果只是要打某个接口,前面说的"App 当加密器/代理"可能几分钟搞定,比还原算法优雅。先问"我到底要什么",避免为逆向而逆向。
- 产出接口化的加解密能力(本地服务/库),而不是一次性脚本。无论走哪条路,最终封装成"明文进密文出"的稳定接口,后续所有攻击(fuzz/越权/重放)都复用它。

### 代理逃逸——部分流量不走系统代理
- 这是代理逃逸(App 主动不读系统代理,直连 socket)。先确认:抓到的和抓不到的是不是不同域名/不同网络库。关键接口自己 new Socket 直连就绕过了系统代理设置。
- 用透明代理/VPN 模式在网络层强制重定向(iptables REDIRECT / tun 抓包),不依赖 App 主动走代理。链路层劫持对代理逃逸免疫,因为它劫的是数据包不是代理配置。
- 分两种:若是 HTTPS+Pinning,叠加前面的 unpinning;若是自定义 TCP,回到二进制协议 + 端点 hook。代理逃逸常和 Pinning/自定义协议叠加出现,分层解决。
- 转端点 hook:DoH/自定义 DNS 让链路劫持失效时,直接在 App 里 hook 网络发送函数取明文,或 hook 它的 DNS 解析/连接函数。App 内部一切绕过对"在 App 里 hook"都无效。
- 转 syscall/eBPF 全量观测:在系统调用层记录所有 connect/write,和你抓到的对比,精确定位哪些连接漏了、连到哪。用最底层的观测面做流量审计,不留死角。
- 终极兜底是"在 App 与内核之间"截:tun 模式全量接管 + hook 加密前明文,两者叠加。链路层保证抓到所有包(哪怕密文),hook 层保证拿到明文语义,组合起来无遗漏。

### iOS App 逆向的差异化决策
- 核心方法论一样(抓包定性→定位加密→hook 取值),但工具链和环境不同:iOS 是 Mach-O/Objective-C/Swift、有沙盒和签名限制。先决定越狱还是不越狱,这决定了后续所有手段。
- 越狱下和安卓类似:Frida/objection 做 hook,class-dump/Hopper/IDA 看 OC 方法,SSL Kill Switch 破 pinning。OC 的方法名通常没混淆,比安卓还好读,顺着方法名找 encrypt/sign。
- 转免越狱路线:重签名注入 Frida gadget(用 objection patchipa / 手动 dylib 注入),或用非越狱的抓包 + 描述文件。能力受限但能覆盖大部分 hook 需求。
- Swift 比 OC 难逆:先 demangle 符号,重点还是转动态 hook(hook 到方法就行,不必读懂 Swift 实现)。Swift 静态逆成本高,更依赖运行时取值。
- 转越狱隐藏 + 环境处理:用越狱隐藏工具过检测,或换更干净的越狱方案。若加固太狠,退回"只抓包 + 端点 hook 关键函数",不追求全量控制。
- 和安卓 so 一样处理:逆 Mach-O 里的 native 函数或 hook 它,战场从 OC/Swift 层转到 native 层,方法论完全复用安卓 so 那一套。

### JSON 字段 base64 解出来还是乱码
- 说明 base64 里面还有一层。乱码判形态:高熵→还是密文(还得解密)、开头 1f8b→gzip、开头 78 9c→zlib、又像 base64→再 decode 一层。base64 只是编码,不等于终点。
- 试着 gunzip,若出结构化数据(JSON/文本)就到底了;若还是高熵,那是"先加密再压缩"或"先压缩再加密",继续按形态剥。记住剥的顺序要和加密时相反。
- 回到 hook:与其猜这层怎么解,不如 hook 处理这个字段的解密函数直接看它怎么解、用什么 key。字段级嵌套加密最快的破法是运行时观察那段处理代码。
- 检查变体:URL-safe base64(- _ 替换 + /)、无填充、或根本不是 base64 是 base62/base58/hex/自定义字母表。换对应解码器,或看 App 里的编码函数确认字母表。
- 转"以 hook 为准"校验:别再盲猜层次,在 App 里 hook 这个字段从密文到明文的完整处理链,把每一层的中间值打印出来,看清真实的编码/加密顺序,再照着实现。
- 还原出稳定的剥离流水线(decode→decrypt→decompress 固定顺序)封装成函数,或直接复用 App 的解密函数做 RPC。一次搞清结构,后续批量套用。

### WebSocket / 长连接协议逆向
- 先抓 WS 握手和帧:确认是标准 WS(有 Upgrade 握手)还是自研长连。标准 WS 抓包工具能拆帧,看每帧 payload 形态(文本/二进制/加密)。定性后再定位加密。
- 拆两层:WS 是传输层,里面的加密 payload 才是业务协议。先解密单帧,再分析业务协议结构(命令字、序号、body 常是 protobuf/JSON)。别把 WS 帧结构和业务协议混为一谈。
- 叠加 unpinning,或转端点 hook:hook WebSocket 的 send/onMessage 回调,在加密前/解密后取明文帧。长连接框架的收发回调是最好的 hook 点。
- 转自定义二进制协议还原:按 TCP 流找长度字段做分帧,处理粘包/分包,再逐帧判结构。同时 hook 长连库的编解码器定位打包函数。
- 转"在连接内注入"思路:长连接有状态(序号、会话密钥),离线重放单帧没用。改为 hook 已建立的连接,在它的发送函数里注入你的帧,复用它的会话状态和加密。
- 用活体连接:让 App 建好连接后,通过 hook 在这条已认证的连接上发你构造的业务帧。你借的是 App 已经完成的握手+认证+加密上下文,自己从零建连几乎不可能。

### 二进制自定义协议:分包粘包与 TLV
- 找长度字段。多数自定义协议是"长度前缀":开头 2/4 字节是本消息长度。对比多条消息,看开头哪几个字节的值恰好等于后续内容长度,那就是长度域。定位长度域=解决分包粘包。
- 常见是 TLV(Type-Length-Value)或固定头+body。做差分:多发几个不同操作,看哪些字节固定(魔数/版本/命令字)、哪些变化(序号/时间戳/payload)。固定的是协议骨架,变化的按语义猜。
- 关联行为:每种操作抓一次,记录它的 cmd 值,建 cmd→功能映射表。同时静态里搜 switch/case 或 cmd 常量定义,反编译里的 cmd 分发逻辑直接给你完整命令表。
- 分层:先解决协议框架(分帧+头部),body 解密是另一子任务,转到加密还原流程(hook 加解密函数)。框架层和加密层分开攻,别一锅炖。
- 换分帧假设:可能是定长消息(每 N 字节一条)、或用分隔符(特定字节序列分隔)、或有转义机制。逐个假设验证,或直接静态看编解码器怎么切帧,别在字节里瞎猜。
- 校准字节序:长度和数值字段试大端和小端,哪个解出来合理(长度等于实际内容长)就是对的。自定义协议大小端两种都常见,拿"长度域自洽"当校验锚点。

### 账号接管:定位登录 / token 刷新逻辑
- 抓登录全流程:账号密码怎么加密传、服务端返回什么(token/refresh_token/session)、后续请求怎么带 token。先画出"登录→拿 token→带 token 访问→token 过期→刷新"这条链。
- hook 密码输入到发送之间的处理:常是 RSA 加密密码 + 传输层再加密。定位密码加密函数,理解是可重放(固定加密)还是带随机(每次不同)。这决定能否离线构造登录包。
- 分析刷新接口:refresh_token 的有效期、是否一次性、刷新时校验什么。红队关注点:token 泄露后能续多久、能否绕过二次验证刷新。转到 token 生命周期的逻辑漏洞分析。
- 转向:账号接管未必要走登录。看有没有免密逻辑(token 直接注入、设备信任、越权改绑手机)、或者利用已有 token 做操作。验证码挡的是登录入口,不一定挡业务接口。
- 转"活体+逻辑"维度:用 App 代理发合法登录后拿 token,再研究拿到 token 后的越权/改绑/信息泄露。把攻击重心从"伪造登录"移到"合法登录后的逻辑漏洞",避开登录处的强加密强风控。
- 评估必要性与手段:若确需批量,用还原好的加密能力做加密代理批量发;但更要意识到批量登录必触发风控,红队价值通常在"单账号深度接管"而非"批量",按目标调整。

### 环境搭建卡死(设备/root/版本不匹配)
- 先止血,别边搭边试。列出环境依赖清单:安卓版本、架构(arm64/arm)、frida-server 版本要匹配 client、root 方案(magisk)、目标 App 的最低版本要求。一次对齐,别东试一下西试一下。
- 严格对齐 frida-server 和主机 frida 工具版本号(必须一致),架构要和设备 CPU 一致。这是最常见坑,版本号差一点就连不上,先把这个基础打稳。
- 转模拟器/云真机:用支持 root 和 arm 转译的模拟器,或云真机服务。注意 App 可能检测模拟器,需配套过模拟器检测。设备不是唯一解,虚拟环境+反检测常够用。
- 转反模拟器检测:hook 检测点(getprop 里的模拟器特征、传感器缺失、特定文件),或用更真实的模拟器/真机。若模拟器成本太高,回到物理设备路线。两条腿走路,哪条通用哪条。
- 战略转向静态/离线:如果动态环境是无底洞,把能静态做的(拉 so 用 unidbg、纯反编译读逻辑)先做掉,减少对脆弱动态环境的依赖。环境是手段,别让搭环境变成主线任务。
- 沉淀标准化环境:固化一套可复用的 root+frida+抓包镜像/脚本,新目标直接套用。把环境搭建从"每次踩坑"变成"一键就绪",这是红队工程化的基础投资。

### 差分分析法逆向未知协议
- 差分分析(黑盒)。对同一操作发多次,对比报文:找出不变部分(协议头/固定字段)和变化部分(序号/时间/随机数/业务值)。再改单个输入(改用户名一个字),看报文哪里变,建立"输入字段↔报文位置"映射。
- 雪崩说明是分组/流密码整体加密,字段级差分在密文上失效。转到"加密前"差分:hook 拿到明文再差分,或直接放弃密文层差分,转攻加密还原(拿到明文后一切好办)。
- 时间维度差分:间隔不同时间发相同请求,看哪个字段随时间单调变→时间戳;每次都变但无规律→随机数/nonce;完全不变→固定配置。用"控制时间"这个变量做判定。
- 改已知数值观察:把某数值参数从 1 改到 255 再改到 256,看报文对应字节怎么变,推出是定长 int(第 256 时进位到下一字节)还是 varint。用边界值探编码方式。
- 转白盒补充:差分给你结构假设,拿这些假设回反编译/hook 里验证和补全。黑盒差分和白盒逆向是互补的——差分快速起步定位,白盒精确确认语义。两者结合。
- 脚本化采集+对比:自动发变体请求、自动 diff 报文、自动标注变化位。对字段多的复杂协议,自动化差分比手工肉眼快得多,也更不容易漏掉细微变化字段。

### 完整性校验 / 防篡改(重打包被拒)
- 先定位校验类型:签名校验(比对 APK 签名)、文件哈希校验(校验 dex/so 完整性)、还是 CRC。看报错时机和内容。对策:能不改文件就不改——优先用运行时注入(免重打包)绕过一切文件校验。
- hook 签名校验点:hook PackageManager.getPackageInfo / getPackageInfo 返回的签名,让它返回原始签名值。或找到自校验函数直接 patch 成通过。把"读到的签名"伪造成合法值。
- 转 native patch/hook:hook native 校验函数返回值,或在校验前把内存里的比对基准改成实际值。so 自校验通常是读自己文件算哈希比对,hook 掉哈希比对结果即可。
- 这是硬骨头,转向"不篡改客户端"路线:放弃改 App,改用纯 hook(运行时注入不改文件)+ 抓包分析。服务端校验完整性时,任何本地篡改都会暴露,那就别篡改,只观测和用现成能力。
- 回到反调试/反 hook 隐藏维度:先把注入框架藏干净(隐藏 frida/xposed 特征)再谈注入。检测 hook 和检测调试是同一类对抗,用同一套隐藏手段应对。
- 转纯网络侧 + 活体:完全不碰客户端二进制,靠抓包 + 用干净 App 当加密代理发请求,把攻击面收缩到服务端接口的逻辑漏洞。客户端防得再死,服务端接口还是要处理请求的,那才是最终战场。

### 国密算法(SM2/SM3/SM4)专项
- 方法论一样,坑在细节。SM4 类比 AES(分组 16 字节,注意 ECB/CBC 和 IV)。SM3 类比 SHA-256 做哈希/HMAC。SM2 类比 ECC 做非对称。先确认具体用了哪几个,别笼统当"国密"。
- 最大的坑是密文排列顺序:SM2 密文有 C1(椭圆曲线点)、C2(密文)、C3(哈希),标准是 C1C3C2 但很多实现用 C1C2C3,还有带不带 04 前缀的区别。逐一试排列组合,拿 App 实测密文对齐。
- 排查同 AES:模式(ECB/CBC)、IV、填充(PKCS7)、key 长度(16 字节)。国密库之间实现差异也会导致细节不同,以 App 一组真实明密文为金标准逐项对齐。
- 转成熟国密库(gmssl、bouncycastle 国密扩展、各语言的 sm-crypto),别用不支持国密的标准库硬套。选对库能省掉大量密文格式的坑。
- 回到通用退路——黑盒 RPC:不管它是不是国密、有没有魔改,hook 那个加解密函数当黑盒用。算法是什么对黑盒调用无所谓,这是所有"复现困难"场景的统一出口。
- 同私钥定位思路:客户端签名必然要用私钥,hook 到私钥或签名函数当签名 oracle。想真正破 SM2 拿私钥靠密码分析不现实,靠"客户端持有私钥"这个事实去 hook 才是实战路径。

### 目标是打漏洞:构造合法加密报文才能触达
- 先把"加密外壳"和"漏洞载荷"分开。你需要的是:能对任意明文载荷加密成合法报文的能力。优先用 App 当加密器(hook 注入你的 payload 让 App 加密发出),而不是从零复现算法。
- 能——加密是透明通道,你的 payload 明文里带什么特殊字符,解密后服务端拿到的就是什么。关键是确保 payload 进了被加密的那个字段。用加密代理让你能像打明文接口一样打这个字段。
- 搭加密代理中间层:工具发明文→代理加密签名→转发→响应解密→回给工具。这样把加密接口"降维"成普通明文接口,所有 Web 自动化工具都能直接用。这是攻加密接口漏洞的核心工程手段。
- 代理里集成签名逻辑:每次转发前用 hook 到的签名能力对当前(含 payload 的)明文重新签名。也就是代理不只加密,还要复现完整的"加密+签名"组装流程,保证每个变异 payload 都是合法报文。
- 控制变量确认:先发一个已知合法的正常请求确认通道通、再发一个明显的探测 payload(如报错注入探测)。若正常请求通、探测无反应,可能是漏洞不存在或被过滤;若正常请求都不通,是加密构造问题。分层排除。
- 转攻击面 + 信息维度:这个接口硬,换其他接口;或先做信息收集(还原出的协议里可能暴露内部接口路径、参数、版本),用协议还原的成果指导找更软的单点。协议还原本身就是一次深度信息收集,别只盯着一个洞。

## 加固脱壳的判断

### 拿到一个 APK 先判是否加固
- 先判"是不是加固/壳",别急着反编译业务逻辑。判据:解包后 classes.dex 里 Application 类极小、真实业务类几乎不存在、只有一个壳的 Loader;lib 目录出现 libjiagu/libshell/libsecexe/libDexHelper 之类 SO;assets 里有加密的 dex blob(体积大、熵高)。只要主 dex 找不到业务代码,基本就是壳。别在壳的 Loader 上浪费时间读代码。

### 识别是哪一家加固厂商
- 要,厂商决定脱壳打法。判据靠特征:SO 名、包名前缀、assets 文件名、注册的 native 方法名。不同厂商壳的 dex 释放时机、反调试强度、是否抽取(方法体抽空)差别巨大。
- 转向行为指纹:看它在 Application.attachBaseContext 里调了什么、有没有自定义 ClassLoader、有没有 DexClassLoader 加载临时释放文件。用现成识别工具(如 apkid)先跑一遍拿个先验,再人工校正。

### 整体壳 vs 抽取壳的分叉判断
- 这是最关键的分叉。整体壳:完整 dex 在内存里某刻是完整的,dump 内存即可。抽取壳:dex 结构在,但方法的 code_item 被抽空,运行到该方法时才由 native 回填。判据:静态看 dex 里方法 insns 长度为 0 或指向异常偏移、大量方法 code_off 相同或为 0。判错了会导致 dump 出来全是空方法。
- 用 dex 解析工具统计 code_item,如果绝大多数方法体为空但类结构完整,就是抽取。此时整体 dump 无效,要转向"主动调用 + 运行时回填后再抓"(fart 类方案)。

### 优先选脱壳工具的顺序
- 遵循"由粗到细、由通用到专用"。先试通用一键(如 frida-dexdump / drizzleDumper)针对整体壳快速出货;不行再上 hook 时机型(内存 dump);再不行上定制(fart/BlackDex 类主动调用脱抽取)。原则:先花 5 分钟试最省事的,别一上来就编译定制 ROM。
- 正常,dump 常有脏数据。转向筛选:按体积和有效类数量排序,丢弃壳自身的小 dex,对大 dex 用 baksmali 验证可反编译性,再合并修复。

### frida-dexdump 出不来时的转向
- 先分三种可能:一是 frida 被反调试/反注入干掉了(进程秒退或检测到 gadget);二是 dex 从没以明文完整驻留内存(抽取壳);三是时机不对,dex 释放后又被擦除。判据:看 frida 是否稳定 attach、进程是否存活。
- 转向对抗维度:换 frida-gadget 注入(改包重打)、用 magisk 隐藏、patch 掉反调试点、或改用非 frida 的脱壳方案(如基于 xposed/lsposed 的 fart,或魔改 ART)。不要死磕 frida 本身。

### 抓 dex 的最佳时机点
- 经典时机是 dex 加载入口:DexFile 构造、DexClassLoader、或 ART 的 OpenMemory/DefineClass/LoadMethod。在这些点 dump 内存中的 dex 头(魔数 dex\n035)最稳。判据:hook 命中时读 begin 指针拿到完整 dex_file 结构。
- 说明读的 size 不对或 dex 分段。转向:按 dex header 里的 file_size 字段重读,或扫描进程内存里所有 dex 魔数区段全量 dump 再逐个验证。

### 反调试导致进程秒退
- 先定位反调试点:常见 ptrace 自附加、检测 TracerPid、检测 /proc/self/status、检测 frida 端口 27042、检测 gadget so 名。用 strace 或 hook 关键系统调用看它卡在哪个检测。
- 转向降维:直接换环境——用 root + magisk 隐藏 + 定制脱壳 ROM,或用真机 vs 模拟器切换(有的壳只检测模拟器),把"对抗单点检测"转成"换一个它检测不到的运行底座"。

### dump 后 dex 修复(header/校验)
- 这是常见的,dump 出的内存 dex 头里 checksum、signature、file_size、map_off 可能被壳改过或与实际不符。用修复脚本重算 checksum(adler32)和 SHA1 signature,修正 file_size。多数工具反编译只校验这几项,修好即可。
- 转向定位段错位:用 010 editor 对照 dex 格式手工核 map_list 各段 offset,或换更宽容的解析器(jadx 有时比 baksmali 宽容),不行就只提取 string/method 表做静态线索,放弃完整反编译。

### 抽取壳:方法体空,怎么拿回代码
- 核心思路是"主动调用触发回填":让每个方法都被 ART 解释执行一次,壳会在执行前把 code_item 填回,在填回后、执行前 dump 该方法。这就是 fart 的原理——魔改 ART 在 ArtMethod 调用点导出方法体,再离线重组进 dex。
- 转向遍历策略:用反射枚举所有类的所有方法主动 invoke(注意 catch 崩溃),覆盖冷门方法;或对特定业务类手动触发。仍有漏的就接受部分脱壳,针对目标函数点对点补。

### 只需要一个关键函数,值不值得全脱
- 不值得。全脱成本高。转向精准打击:直接对目标函数 hook 参数和返回值(动态观测),或只脱含该函数的那个类。红队目标导向——能拿到输入输出映射就够了,别追求"完整还原源码"。
- 转向 native 逆向维度:用 IDA/Ghidra 静态分析 SO,或 frida hook 该 native 函数看参数;若是 JNI 注册的动态函数,先 hook RegisterNatives 拿到真实函数地址再分析。

### SO 加固(加壳的 native 库)的判断
- 判据:IDA 打开 SO 发现大量控制流平坦化(分发器 + 状态变量)、字符串加密、或 .init_array 里有自解密代码(段在运行时才明文)。看到 entry 附近 mprotect + 循环异或,基本是运行时解密壳。
- 转向动态 dump SO:让它跑起来自解密后,从内存 dump 已解密的 .text 段,再用 IDA 静态分析;ollvm 平坦化则用符号执行/去平坦化脚本(如 D-810 / deflat)还原。

### 反编译工具选型(jadx vs 反汇编)
- jadx 是尽力反编译,遇到复杂/混淆会出错甚至误导。判据:关键逻辑处出现 goto、类型丢失、明显不合逻辑的代码时,不要信 java 视图。
- 转向 smali 层:直接看 baksmali 出的 smali,它是 dex 的忠实反汇编,不会像 jadx 那样"猜错"。红队核对关键控制流一律以 smali 为准,java 只当阅读辅助。

### 混淆(ProGuard/R8/DexGuard)下的定位
- 名字混淆不影响逻辑,靠"锚点定位"而非读名字:从字符串常量(URL、错误提示、SP key)、系统 API 调用(Cipher/MessageDigest/OkHttp)、资源 id 反查引用它的代码,顺藤摸瓜。
- 转向动态:hook 解密函数(通常一个统一的 static String decrypt(...))批量还原字符串;或运行时 hook 目标 API(如 Cipher.doFinal)直接观测明文数据流,绕过静态还原。

### 判断内存里是否曾出现完整 dex
- 做个快速探测:hook libart 的 DefineClass/OpenMemory,打印每次加载的 dex 大小和方法数。如果某刻加载了一个方法数完整、code 非空的大 dex,说明整体壳,直接 dump 内存即可;如果加载的 dex 方法体空,是抽取。用数据说话别猜。
- 转向逐段收集:对每次 DexClassLoader 加载都 dump,最后合并;注意插件化框架(如热修复)会运行时下发额外 dex,需触发对应功能才加载。

### 壳检测到 root/环境后降级运行
- 关键功能不跑,抽取壳就不回填。先过 root 检测:magisk denylist / zygisk 隐藏、hook root 检测点(检测 su 路径、magisk 包名、ro.debuggable)。判据:功能恢复正常。
- 转向无 root 路径:用 VirtualApp/双开框架在应用层脱壳,或用 frida-gadget 免 root 注入,或直接换真机物理环境。把"绕过检测"转成"换一个天然合规的底座"。

### 加壳后的资源/清单信息还可信吗
- 能,而且该先做。加固一般不改 Manifest 和资源(改了 App 跑不起来)。从 Manifest 拿包名、组件、权限、exported 组件、深链、network_security_config,这些是攻击面线索,不受壳影响。判据:aapt/apktool 能正常解出 Manifest。
- 转向只解 Manifest:用专门解析 AXML 的工具单独提取二进制 Manifest;资源报错常因资源加固(如某些壳加密 resources.arsc),但不影响你拿组件清单,别被资源卡住。

### 脱壳产出去验证正确性
- 三个验证:一看目标关键类/方法体是否非空且逻辑合理;二看方法总数是否接近原 App 规模(太少说明漏脱);三试重打包能否运行(能跑说明 dex 结构 OK)。别看到出 dex 就以为完事。
- 转向补脱:说明还有 dex 没抓到(多 dex/延迟加载/插件),回到加载 hook 触发更多功能路径,或对缺失类点对点主动调用回填。

### 目标只是抓包/看协议,要不要脱壳
- 先别脱。抓包成本远低于脱壳。先上代理抓 HTTPS。判据:能看到明文请求就够开展接口测试。脱壳是为了看客户端算法(签名/加密),不是目的本身。
- 转向绕 pinning:frida hook TrustManager/OkHttp CertificatePinner,或用 objection 一键、或改包禁用 pinning。若 pinning 也在 native/加固里,才回头考虑脱壳去定位 pinning 逻辑。

### 抓包看到签名参数(sign/token)才需要脱壳
- 这才是脱壳的真正动机——要还原 sign 算法。但仍有更省的路:先 hook 生成 sign 的函数(找调用 MessageDigest/Mac/自定义的点),观测输入拼接规则,黑盒还原算法,不必完整脱壳。
- 转向 native hook:frida hook 该 SO 导出/JNI 函数,或直接 RPC 调用它——把加密函数当黑盒 oracle 远程调用,连算法都不用还原就能批量算 sign。

### 决定放弃脱壳的止损点
- 设止损:如果厂商壳是最新商业强壳 + 抽取 + native 混淆 + 强反调试,且你目标只是某个数据,投入产出严重失衡时就该转。判据:核心目标能否用旁路达成。
- 转攻击面正交维度:服务端接口越权/逻辑漏洞(客户端再硬服务端可能烂)、抓包做参数篡改、组件暴露(exported activity/service/provider)、深链、WebView 漏洞、备份提取数据。客户端加固挡不住服务端的锅。

### exported 组件——绕开加固的捷径
- 有,查 exported 组件。Manifest 里 exported=true 的 Activity/Service/Provider/Receiver 是外部可直接调用的攻击面,与加固无关。判据:找到未鉴权的 exported ContentProvider(可能任意读文件)、可被 intent 拉起的内部页面。
- 转向 permission 分析:看是不是 signature 级还是 normal 级(normal 级恶意 App 可申请),或组件内部逻辑对 intent 参数信任(路径穿越、SQL 注入到内部 provider),从数据流找洞而非从组件门禁找。

### WebView/H5 混合应用的判断
- 未必。混合应用的核心逻辑常在 H5/JS 里。判据:功能页是 WebView。转向 JS 层:抓 H5 请求、看 addJavascriptInterface 暴露的 native 接口(可能 RCE)、看 WebView 是否开 file 访问、是否加载可控 URL。这些不需要脱壳。
- 转向运行时:开 WebView 远程调试(chrome://inspect,若 debuggable 或 hook setWebContentsDebuggingEnabled 强开),在 devtools 里直接下断点看明文 JS 逻辑,比静态还原快。

### 加固 App 的本地数据/存储提取
- 能,root 下直接读 /data/data/包名/,拿 SP、db、缓存、token。加固保护代码不保护运行时落地的数据。判据:数据库/SP 里有明文凭据、缓存的响应。
- 转向拿密钥:密钥通常在运行时生成或从 native 取,hook 打开数据库的函数(SQLiteDatabase.openOrCreate 或 SQLCipher 的 key 传入点)拿明文 key;或直接 hook 读数据的上层 API 拿解密后的对象,绕过存储加密。

### 多 dex / 动态加载导致漏脱
- 很可能是动态加载:热修复、插件化、或首次使用时才从网络/assets 解密加载的 dex。判据:静态包里没有,但功能能用。这类 dex 加固时可能没打进主 dex。
- 转向触发式 dump:在 App 里手动走到那个功能触发加载,同时 hook DexClassLoader/InMemoryDexClassLoader 的构造把 dex 落地;网络下发的还可以在解密后、加载前那一步 dump 明文。

### 判断该在 java 层还是 native 层动手
- 先看 java 层锚点是否直连 native:目标 java 方法是不是 native 声明、或很快调到 System.loadLibrary 的库函数。判据:java 里就一行 native 声明,逻辑必在 SO。反之逻辑在 dex,脱壳解决。
- 转向数据流跟踪:hook java 入口打印参数,再看它把数据传给谁;跟到 native 边界(JNI 调用)就转 SO 分析,没过边界就在 dex 里继续。以数据流向决定战场,别凭感觉。

### 壳的反 hook(检测 frida/xposed)
- 壳可能校验函数入口指令、扫描内存里 frida 特征、或检测 inline hook 的跳转。判据:hook 前正常、hook 后异常。先定位它检测的是哪种(校验和/内存扫描)。
- 转向硬件/非侵入观测:用 stalker 做指令级 trace 而非 inline hook,或用 gdb 硬件断点、或魔改 ART 从底层导出(fart 不改目标进程可见特征),把"被检测的 hook"换成"目标看不见的观测手段"。

### 一键脱壳工具出多个 dex 怎么合并
- 先分类:壳自身 dex(小、类是 loader)丢弃;业务 dex 保留。用工具把有效 dex 合并成 jar(dex2jar)或直接多 dex 一起丢 jadx。判据:合并后目标类都在且引用能解析。
- 转向去重:同名类保留 code 非空、方法完整的那份(抽取壳回填后的版本优于原始空版本);用脚本按方法体是否为空择优合并,别简单覆盖。

### 加固强度与目标价值的性价比决策
- 用"性价比矩阵"决策:目标价值高 + 有旁路(服务端/组件/抓包)→ 先走旁路;目标价值高 + 必须客户端算法 → 投入脱壳但只做点对点;目标价值低 → 直接跳过。别对着壳硬刚耗光时间预算。
- 转向情报共享与分工:壳一样的话脱壳方案可复用,一人攻壳其余人打服务端并行;信息互通避免重复造轮子。红队里"换个人换个维度"本身就是有效转向。

### 脱壳环境:模拟器 vs 真机 vs 定制 ROM
- 环境是常被忽视的变量。判据:壳检测模拟器就用真机;需要魔改 ART 就上定制 AOSP ROM(如脱壳专用 ROM);要免 root 就用 VirtualApp。先确认当前壳最忌讳哪种环境再选。
- 转向应用层方案:没 root/没定制 ROM 时,用 frida-gadget 重打包 + 应用层脱壳(BlackDex 这类可无 root/在目标进程内脱),把对环境的依赖降到最低。

### iOS 客户端:砸壳而非脱壳
- iOS 的"壳"是 App Store 的 FairPlay DRM 加密(Mach-O __TEXT 加密),要"砸壳"(decrypt)才能静态分析。判据:otool -l 看 cryptid=1 就是加密的。工具:frida-ios-dump、dumpdecrypted。
- 转向动态:iOS 上多用 frida hook Objective-C/Swift 方法观测行为,或 cycript/lldb 运行时分析;OC 的 runtime 特性让动态观测往往比静态砸壳后逆更高效。

### 判断字符串/资源是否被单独加密
- 说明有字符串加密/资源保护,独立于 dex 加固。判据:代码里全是 decrypt("乱码") 或 char 数组拼接。别静态硬解。
- 转向 hook 解密函数批量还原:定位那个统一 decrypt 入口,frida hook 打印所有 (密文→明文) 对,一次性还原整个 App 的字符串;或对目标处运行时打印。静态逐个解太慢。

### 加固 App 的调试属性与 debuggable 强开
- 先想办法让它可调:改 Manifest debuggable=true 重打包(可能触发签名/完整性校验),或用 ro.debuggable 全局可调 ROM,或 hook ApplicationInfo.flags。判据:能 jdwp/frida 接入。
- 转向绕签名校验:hook PackageManager.getPackageInfo 的签名返回值、或 hook 壳自校验函数、或用不改包的注入方式(frida attach 而非重打包)。把"改包被校验"换成"不改包注入",避开完整性检测。

### 脱壳全程被卡死,回到目标本身重新审题
- 回到元问题:我到底要什么?把"脱壳"这个手段放下,重列达成目标的所有路径。判据:目标是数据→找数据落地点(存储/日志/内存);目标是接口→抓包 + 服务端;目标是算法→hook 黑盒 oracle 远程调用。
- 那就把范围缩到极致:只脱包含目标的那一个类/一个方法,用最激进的运行时 dump(命中即抓),接受脏数据人工修。红队最忌钻牛角尖——手段服务目标,目标不变则换尽一切手段。
