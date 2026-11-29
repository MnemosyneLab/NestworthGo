# Gio 数据维护原生验收 · 2026-11-29

Mac mini，Apple Silicon，macOS 27.2（26B123），Go 1.27.4。Wails 和修复前 Gio 的签名包均来自主干 `ab51751381e46c9623c0cceb6ccff11303df4f5b`，修复后的 Gio QA 包来自 `5d61bfa592e1a9963219a24fdb6a211f2e228d8a`，两者的包内构建信息均为 `vcs.modified=false`。本验收提交追加报告和原图。云电脑报告用于定位差异，下表记录独立的 Mac 原生结果。

构建、签名验证和启动分别执行，沿用固定的 `Nestworth.app`（`com.nestworth.dev`）和 `Nestworth Gio.app`（`com.nestworth.gio`）。启动前核对签名、身份、包内提交、数据库及设置路径、合成标记 `Analytics QA`。两端使用同源的独立 SQLite 副本，均为简体中文、Asia/Singapore、ISO 日期及相同浅紫配色。尺寸为 `1280×800` 和 `900×600` 逻辑像素，截图保留原始 Retina 像素和窗框。

## 缺口发现与范围

| 验收 | Mac 原生结果 | 原图 |
| --- | --- | --- |
| 主干复现 | Gio 行情页只有通用查看入口。缺 FX 健康页显示 97 个缺口和 2 项人工前置条件，禁用「全部修复」但未说明原因。Wails 行情页直接显示 97 项问题。 | [主干 Gio 行情](screenshots/before-gio-1280-light-market-header.jpg) · [主干 Gio 健康](screenshots/before-gio-1280-light-health.jpg) · [Wails 行情](screenshots/wails-1280-light-market-header.jpg) |
| 四组尺寸主题 | 两端打开同一缺 FX 场景，均为 97 和 2。新版 Gio 区分可自动修、需手工处理、其他覆盖发现。人工前置阻塞批量时，禁用按钮旁说明没有可自动修复的项目并提示先处理前置条件。信息性暂估与无法自动修复分开表达。 | [1280 浅 Wails](screenshots/wails-1280-light-health.jpg) · [1280 浅 Gio](screenshots/gio-1280-light-health.jpg) · [1280 深 Wails](screenshots/wails-1280-dark-health.jpg) · [1280 深 Gio](screenshots/gio-1280-dark-health.jpg) · [900 浅 Wails](screenshots/wails-900-light-health.jpg) · [900 浅 Gio](screenshots/gio-900-light-health.jpg) · [900 深 Wails](screenshots/wails-900-dark-health.jpg) · [900 深 Gio](screenshots/gio-900-dark-health.jpg) |
| 查看缺口与原焦点 | AUD/SGD 的「查看缺口」进入限定该货币对的汇率页，显示 2026-10-10 至 2026-11-28 和缺少期初报价。Gio 此时隐藏全局更新。点状态返回健康时仍保留该范围，提醒「全部修复覆盖整个家庭」。原来的返回按钮分别恢复行情状态按钮和健康页「查看缺口」的实际焦点。 | [Wails 限定行情](screenshots/wails-1280-light-view-gap.jpg) · [Gio 行情状态](screenshots/gio-1280-light-market-header.jpg) · [Gio 限定行情](screenshots/gio-1280-light-view-gap.jpg) · [Gio 限定健康](screenshots/gio-1280-light-scoped-health.jpg) |
| 现有直接入口 | 可直接打开 AUD/SGD 报价历史，保留原发现日期，Escape 回到历史按钮。AAPL 快照发现聚焦 2026-10-15 至 2026-11-01，返回原快照按钮。原有依赖范围、报价历史及 Agent 证据入口继续可访问。 | [Gio 报价历史](screenshots/gio-1280-light-gap-quote-history.jpg) · [Gio 快照范围](screenshots/gio-1280-light-snapshot-scope.jpg) |
| 可自动修复 | SYNFIX 合成样本有 2 个计数问题、1 个可执行项、0 个人工前置条件。缺历史价格的范围是 2026-10-05 至 2026-11-27，另一个快照发现归入其他覆盖情况。两端从「全部修复」打开预览，预计 2 次请求，随后取消。Gio Escape 恢复到「全部修复」。 | [Wails 分类](screenshots/wails-1280-light-automatic.jpg) · [Gio 分类](screenshots/gio-1280-light-automatic.jpg) · [Wails 批量预览](screenshots/wails-1280-light-automatic-preview.jpg) · [Gio 批量预览](screenshots/gio-1280-light-automatic-preview.jpg) |

## 补录、报价和健康状态

| 验收 | Mac 原生结果 | 原图 |
| --- | --- | --- |
| 手工补录与取消 | 单独的「添加手动报价」进入表单，保留 AUD/SGD、问题日期范围，预填生效日 2026-10-10。Gio 在窄窗录入另一数值后按 Escape，仍有 97 个缺口且焦点回到按钮。按 Return 重开，表单没有残留上次输入。自动化另验证 Escape 不重扫。 | [Wails 窄窗表单](screenshots/wails-900-dark-manual.jpg) · [Gio 窄窗表单](screenshots/gio-900-dark-manual.jpg) · [Gio 取消回焦](screenshots/gio-900-dark-cancel-focus.jpg) |
| 保存、查回及重开 | 在两个独立副本中分别保存一次 AUD/SGD `0.900000000123`。两端均降为 72 个缺口、1 项前置条件，未处理的 AUD/USD 保留。Gio 重开后行情状态和健康列表同为 72。 | [Wails 保存后](screenshots/wails-900-dark-manual-saved.jpg) · [Gio 保存后](screenshots/gio-900-dark-manual-saved.jpg) · [Gio 重开行情](screenshots/gio-900-dark-reopened-market.jpg) |
| 汇率与来源 | 完整样本显示 AUD/USD 0.662778、SGD/USD 0.768028，均为手工报价且参考时间一致。Wails 用行内选择器。Gio 沿用「更改汇率来源」的右侧表单，显示已配置来源并保留报价历史和 Agent 证据的直接动作。Escape 回到原汇率行的来源按钮。 | [Wails 汇率](screenshots/wails-1280-light-fx.jpg) · [Gio 汇率](screenshots/gio-1280-light-fx.jpg) · [Wails 来源](screenshots/wails-1280-light-fx-source.jpg) · [Gio 来源](screenshots/gio-1280-light-fx-source.jpg) |
| 价格记录与详情返回 | 行情的 AAPL 详情进入「数据记录」并读到 US$202.00。两端均回到报价页，Gio 焦点恢复到 Apple Inc 详情按钮。 | [Wails AAPL](screenshots/wails-1280-light-aapl.jpg) · [Gio AAPL](screenshots/gio-1280-light-aapl.jpg) · [Gio 返回](screenshots/gio-1280-light-quote-back.jpg) |
| 零缺口与暂估 | 完整样本显示「没有待处理的缺口」。暂估样本无计数缺口，SYNQ 的旧参考仍被承接，11 月 26 日至 28 日是信息性暂估。Gio 行情页头及健康页同时显示「等待更新」，状态按钮直接可进入健康页。 | [Gio 完整](screenshots/gio-1280-light-complete-market.jpg) · [Wails 暂估行情](screenshots/wails-900-dark-provisional-market.jpg) · [Gio 暂估行情](screenshots/gio-900-dark-provisional-market.jpg) · [Wails 暂估健康](screenshots/wails-900-dark-provisional-health.jpg) · [Gio 暂估健康](screenshots/gio-900-dark-provisional-health.jpg) |

## 数据与检查

关闭应用后只读核对 17 个合成副本的 schema 和表数据。两份保存副本分别只追加 1 条带原精度的 AUD/SGD 手工报价，UTC 引用时间 `2026-10-09T16:00:00.000Z` 对应当地 10 月 10 日 00:00。没有保存取消时输入的报价，也没有覆盖其他报价。只有既有应用启动配置、修订记录和衍生日快照按各样本更新。对保存后的两份数据库分别调用真实 Go 应用服务和 Wails facade，均得到 72 个缺口、0 项可自动修复、1 项前置条件。

相关 Gio 桌面测试、Wails 配对分析回归、响应式守卫、i18n 和可访问性测试通过。测试覆盖健康读取失败与重试、自动修复预览、过期及取消、缺口日期范围和原按钮回焦、人工补录后重扫。原生测试使用了键盘 Escape、Return 及焦点读回。本轮未确认供应商批量执行、未保存来源切换，也未运行 VoiceOver 或性能对比。独立云端 UI 复验由协调者执行。

## PR #308 布局和限定动作复验

本次以同一缺 FX 种子重跑简中 `1280×800` 浅色和 `900×600` 深色。Wails 签名包来自 `ab51751381e46c9623c0cceb6ccff11303df4f5b`，修复前 Gio 来自 `5d61bfa592e1a9963219a24fdb6a211f2e228d8a`，新版 Gio 来自 `dcf7f9bf51ce89bef82db76dc7be7b77d55f4c01`。经签名与版本校验后，将新版原位更新到固定 Gio QA 路径。

| 验收 | Mac 原生结果 | 原图 |
| --- | --- | --- |
| 1280 浅色健康页 | 页面标题为「数据健康」，侧栏入口仍为「数据维护」。97 个缺口和 2 个前置条件在同一摘要卡。「全部修复」位于卡内右侧，原因在卡内可读，「重新检查」独占一行，前置和覆盖分别成组，严重度保留。点击重新检查后仍为 97。 | [Wails](screenshots/pr308-wails-1280-light-health.jpg) · [修前 Gio](screenshots/pr308-before-gio-1280-light-health.jpg) · [修后 Gio](screenshots/pr308-gio-1280-light-health.jpg) |
| 900 深色健康页 | 标题、摘要、按钮、禁用原因、首个前置条件及其动作在首屏完整可读。滚动可达覆盖发现、警告标签、日期和详情动作。 | [Wails](screenshots/pr308-wails-900-dark-health.jpg) · [修前 Gio](screenshots/pr308-before-gio-900-dark-health.jpg) · [修后 Gio](screenshots/pr308-gio-900-dark-health.jpg) · [滚动后](screenshots/pr308-gio-900-dark-health-coverage-scroll.jpg) |
| 1280 浅色限定 FX | 「查看缺口」打开只含 AUD/SGD 的报价页。汇率子标签上方的卡展示 2026-10-10 至 2026-11-28、缺少期初报价、当前报价和历史缺口的区别以及三项动作。原有行内历史、来源和 Agent 证据入口仍可见。 | [Wails](screenshots/pr308-wails-1280-light-scope.jpg) · [修前 Gio](screenshots/pr308-before-gio-1280-light-scope.jpg) · [修后 Gio](screenshots/pr308-gio-1280-light-scope.jpg) |
| 900 深色限定 FX | 三项动作、两端日期和整句历史提醒同屏。汇率行及原动作保持可达。 | [Wails](screenshots/pr308-wails-900-dark-scope.jpg) · [修前 Gio](screenshots/pr308-before-gio-900-dark-scope.jpg) · [修后 Gio](screenshots/pr308-gio-900-dark-scope.jpg) |
| 直接补录和回焦 | 两种尺寸的「补充手工数据」均保留 AUD/SGD、缺口日期范围，并预填 10 月 10 日。深色窄窗输入测试值后按 Escape，仍为 97 个缺口并回焦卡内同一按钮。 | [Wails 窄窗](screenshots/pr308-wails-900-dark-scope-manual.jpg) · [Gio 常规](screenshots/pr308-gio-1280-light-scope-manual.jpg) · [Gio 窄窗](screenshots/pr308-gio-900-dark-scope-manual.jpg) · [取消回焦](screenshots/pr308-gio-900-dark-scope-cancel-focus.jpg) |
| 历史和限定健康 | 卡内历史保留 AUD/SGD 方向和日期范围，Escape 恢复历史按钮。窄窗用 Tab 和 Return 操作历史及「在数据健康中处理」。限定健康只显示相应问题，返回恢复卡内健康按钮，再返回恢复原健康页的「查看缺口」。 | [Wails 历史](screenshots/pr308-wails-1280-light-scope-history.jpg) · [Gio 窄窗历史](screenshots/pr308-gio-900-dark-scope-history.jpg) · [Gio 限定健康](screenshots/pr308-gio-900-dark-focused-health.jpg) · [Gio 卡内回焦](screenshots/pr308-gio-1280-light-scope-return.jpg) |
| 卡内实存 | 从卡内表单在另一隔离副本保存一次 AUD/SGD `0.900000000123`。回执保持精度和日期，焦点回到卡内补录按钮。健康计数降至 72，AUD/USD 保留。 | [回执](screenshots/pr308-gio-900-dark-scope-saved.jpg) · [剩余缺口](screenshots/pr308-gio-900-dark-health-after-save.jpg) |

只读复核七份副本的 schema 和表变化。对照、取消和导航的六份副本没有新增汇率。实存副本只追加一条手工报价，UTC 引用时间为 `2026-10-09T16:00:00.000Z`。Go 应用扫描与 Wails facade 均读到 72 个缺口和 1 项前置条件。手工保存仍使用原写入路径。本轮没有向提供方发起请求。

30 项相关 Gio 桌面测试及 i18n、可访问性测试通过。新增测试核对两种窗口的摘要和分组位置，以及卡内三个动作各自的日期、反向 FX 货币顺序和回焦。原窄窗实存回归在滚动露出补录按钮后继续验证实际点击、保存、重开和无关缺口。

## PR #308 扫描计数和单次 Escape 回归

在 `45dd080a` 重跑来源编辑回归并分别记录失败条件。关闭后的原范围和写入计数符合预期，失败来自共用计数器累计了 3 次扫描，旧断言只计入了 1 次。两次扫描来自可见行情页的进入和成功保存，一次来自进入数据健康。新增断言逐段验证这三次扫描，确认健康页上的抽屉打开、取消、重开期间均无额外扫描、待处理行情扫描或写入。只有明确保存才新增一次写入并重扫一次。产品仍使用原有生命周期。

| macOS 核验 | 结果 | 原图 |
| --- | --- | --- |
| 健康页上的报价来源抽屉 | 在已验签的固定 Gio 包 `dcf7f9bf51ce89bef82db76dc7be7b77d55f4c01` 打开 900×600 深色合成 SYNFIX 问题。先从限定行情进入限定健康，打开「编辑报价来源」。AX 确认输入焦点在提供方搜索词。按一次 Escape，按键后的首次 AX 和截图已显示抽屉关闭、原触发按钮有焦点、SYNFIX 范围保留。 | [实焦](screenshots/pr308-ci-gio-900-dark-source-editor-focused.jpg) · [单次关闭后](screenshots/pr308-ci-gio-900-dark-source-single-escape.jpg) |
| 限定 FX 卡的手工抽屉 | 独立 AUD 合成副本，AX 确认真实焦点在刚录入测试值的汇率框。按一次 Escape，首次 AX 和截图显示抽屉关闭，焦点回到「补充手工数据」。AUD/SGD 日期范围 2026-10-10 至 2026-11-28 和 97 项问题保留。 | [实焦](screenshots/pr308-ci-gio-900-dark-card-manual-focused.jpg) · [单次关闭后](screenshots/pr308-ci-gio-900-dark-card-single-escape.jpg) |

退出后只读核对两个合成副本。报价来源、标的绑定及汇率记录均无写入。抽屉焦点结论来自 Mac 原生实测。Linux 分支检查以 GitHub Actions 在 Ubuntu 上执行的完整 Gio 套件为准。
