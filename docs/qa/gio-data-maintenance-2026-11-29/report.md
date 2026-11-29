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
