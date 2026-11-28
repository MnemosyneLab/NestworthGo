# Gio 待办核查原生对照

## 环境与证据

2026-11-28，在 Apple Silicon Mac mini（macOS 27.2，SDK 27.2）上以简体中文实测。Wails 对照包为 `443e13385293a85e716a9f6b0943b5c087986d2e`，首轮 Gio 原生包为 `04647c2ef008a4b19dbf755c22fe36b86cbd0289`。两包均在干净源码上构建并验证签名和内嵌 Git 版本。应用使用固定身份 `com.nestworth.dev` 和 `com.nestworth.gio`，各次启动均校验隔离数据库与设置路径及合成家庭标记。会话和草稿的写入对比在两端独立副本上复现。Gio 首次端到端写入于 `67453156758ecf03eb818365b867ad1b1583eb26`，最终包重跑投资确认和刷新，重新打开并读回账户会话。原图保留 macOS 截图的像素，Wails 窗口内容因边框在 Retina 截图中少 2 像素。

| 窗口与主题 | Wails | Gio |
| --- | --- | --- |
| 1280×800 浅色 | [原图](screenshots/final-wails-wide-light-review.jpg) | [原图](screenshots/final-gio-wide-light-review.jpg) |
| 1280×800 深色 | [原图](screenshots/final-wails-wide-dark-review.jpg) | [原图](screenshots/final-gio-wide-dark-review.jpg) |
| 900×600 浅色 | [原图](screenshots/baseline-wails-narrow-light-review.jpg) | [原图](screenshots/final-gio-narrow-light-review.jpg) |
| 900×600 深色 | [原图](screenshots/final-wails-narrow-dark-review.jpg) | [原图](screenshots/final-gio-narrow-dark-review.jpg) |

## 投资复核

- 从待办核查进入投资复核。Gio 读取上次发布时显示过期，手动刷新后读回有效发布，日期仍为最新收盘日 11 月 27 日。刷新过程中暂停并行计数读取，直接使用列表返回的全局规则数。Wails 打开页面时自动刷新。[刷新前](screenshots/final-gio-native-stale.jpg) · [刷新后](screenshots/final-gio-native-refreshed.jpg)
- 两端仅确认 AAPL 的 `QA original cost under USD 100`。按 `AAPL` 搜索并用「已了解」筛选仍能看到完整标的组，其中 `over USD 10` 仍待关注。只读 SQLite 逐条核对，前者修订 1→2，各新增一条确认事件和一份回执，后者维持修订 1。两条规则各保留一个原始触发事件，账务活动、影响明细和持仓均各 3 条。[Wails 已了解筛选](screenshots/native-wails-review-acknowledged-filter.jpg) · [Gio 保存](screenshots/final-gio-review-acknowledged.jpg) · [Gio 历史事件](screenshots/final-gio-review-reopened-events.jpg)
- 原生查看「数据不足」的缺报价证据、规则条件版本、忽略标的和历史事件。规则、忽略、历史弹层 Escape 后回到各自入口。窄窗用独立副本实测暂停和启用同一规则，条件版本仍为 1。恢复 Synthetic ignored ETF 后名单为空。SQLite 读回规则修订 1→3、条件版本仍为 1，忽略条目 1→0，账务活动仍为 3 条。Mac Go 测试覆盖写入修订和作用域。[覆盖证据](screenshots/native-gio-review-coverage.jpg) · [窄窗规则](screenshots/final-gio-narrow-dark-rules.jpg) · [暂停后](screenshots/final-gio-narrow-dark-rule-paused.jpg) · [忽略恢复后](screenshots/final-gio-narrow-dark-ignore-resumed.jpg)

## 账户核对

- 同一合成账本选中 5 个活跃账户，预览 11 个检查项。Gio 取消预览后焦点回「开始核对」。正式保存、暂停、继续、整组核对 Harbor Brokerage，随后以相同结束说明部分完成。重启后均从历史打开同一只读会话。两端分别读到 5 份回执，修订依次为 1 至 5。最终只确认 Harbor 的 3 项，其余 8 项保留待核对，旧会话与原有 6 笔账务活动、8 条影响明细逐字段一致，新增关联账务变动为 0。[Wails 开始预览](screenshots/native-wails-reconciliation-start-preview.jpg) · [Gio 开始预览](screenshots/native-gio-reconciliation-start-preview.jpg) · [Wails 完成回执](screenshots/native-wails-reconciliation-finished.jpg) · [Gio 重开回执](screenshots/final-gio-reconciliation-reopened.jpg)
- 账户组默认展开，以便直接访问逐项证据及原回执。三种账户范围筛选、过期预览恢复、关闭后的焦点及取消无持久写入由定向回归覆盖。

## 近期事项

- 两端读到 3 项待处理、1 项近期安排、1 项到账待核实、1 项预留异常。Sydney Reserve Account 的两笔原币预留为 AUD 12,500.00 和 AUD 515.00，合计 AUD 13,015.00，缺口 AUD 12,515.00，本位币换算缺值。最终包实测页面只有一个刷新动作。打开原来源后，关闭侧栏并返回，Gio 恢复焦点至「检查预留」。[Wails 预留](screenshots/native-wails-upcoming-reservations.jpg) · [Gio 近期事项](screenshots/final-gio-upcoming.jpg) · [Gio 同一来源](screenshots/native-gio-upcoming-reservation-target.jpg)
- 到期的 Due Deposit 已过预计到账日 7 天，估计净到账 USD 606.25。Gio 打开同一产品到账草稿，读取返还本金 USD 600，返回后焦点回原按钮。近期安排 Winter Deposit 的 12 月 20 日到期动作打开条款。扩充账本显示 11 月 22 日起可申请的 Synthetic locked product，打开该产品条款。两套账本六个原始和运行副本以 WAL 感知的只读连接校验，现金、持仓、预留、产品及回执均无写入。[Wails 到账草稿](screenshots/native-wails-upcoming-due-target.jpg) · [Gio 到账草稿](screenshots/native-gio-upcoming-due-target.jpg) · [Gio 近期安排](screenshots/native-gio-upcoming-scheduled.jpg) · [Wails 可申请产品](screenshots/native-wails-upcoming-eligible-expanded.jpg) · [Gio 可申请产品](screenshots/native-gio-upcoming-eligible.jpg)

## PR #304 补验

本轮仍用 macOS 27.2 / arm64 和两个固定 QA 包。Wails 对照源码为 `443e1338`，首次 Gio 业务复验为 `998500bd`，后续 Gio 原生包为 `799972b2103465aba41d90b7974d1f2dce81a0be`。各流程从相同的合成源账本独立复制。两端的规则和忽略在 1280×800 浅色窗口验证，复选框另外在 900×600 验证。

| 流程 | 原生操作和读回 | 成对原图 |
| --- | --- | --- |
| 新建和旧规则编辑 | 修改旧规则草稿后 Escape，重开读回 USD 100.12。改成 100.13 并预览，11 月 21–27 日命中 4 天、未命中 1 天、未知 2 天。保存后重开仍读到嵌套全部／任一、原两项标的、EUR 20.06 与当日换汇、滚动 3／7 和 America/New_York。SQLite 确认只改变一个阈值，行修订 2→3、条件版本 1→2。两端新建规则的规范化规格一致，行修订和条件版本均为 1。Gio 空名称保存留在草稿并指出必填字段。 | [Wails 旧规则](screenshots/pr304-wails-old-rule-saved.jpg) · [Gio 旧规则](screenshots/pr304-gio-old-rule-saved.jpg) · [Wails 预览](screenshots/pr304-wails-old-rule-preview.jpg) · [Gio 预览](screenshots/pr304-gio-old-rule-preview.jpg) · [Wails 新建](screenshots/pr304-wails-new-rule.jpg) · [Gio 新建](screenshots/pr304-gio-new-rule.jpg) · [Gio 校验拦截](screenshots/pr304-gio-new-rule-invalid.jpg) |
| 归档 | 两端确认框默认聚焦取消，Esc 或取消后目标规则仍可操作。再次归档后规则从可编辑列表移出。Gio 自动重新发布，原 AAPL 提醒从历史读回「规则归档」，保留条件版本 1 和触发事件，另新增一条归档结束事件。SQLite 确认同一规则行修订 1→2、条件版本保持为 1。 | [Wails 确认](screenshots/pr304-wails-archive-confirm.jpg) · [Gio 确认](screenshots/pr304-gio-archive-confirm.jpg) · [Wails 历史](screenshots/pr304-wails-archive-history-after-reopen.jpg) · [Gio 历史](screenshots/pr304-gio-archive-history.jpg) · [Gio 事件](screenshots/pr304-gio-archive-events.jpg) |
| 从提醒行忽略和恢复 | AAPL 有两条待关注提醒。两端分别提交 7 天、30 天、指定日期与永久忽略，并从忽略名单恢复各次操作。恢复日依次为 12 月 5 日、12 月 28 日与 11 月 30 日，永久选项覆盖同标的所有当前及未来规则。日期必须晚于 Asia/Singapore 的今天。Gio 取消日期和永久确认后均回到原行操作。只读回执核对每端恰有 4 次写入、4 次恢复，原 ETF 忽略仍存在。 | [Wails 菜单](screenshots/pr304-wails-ignore-menu.jpg) · [Gio 菜单](screenshots/pr304-gio-ignore-menu.jpg) · [Wails 日期](screenshots/pr304-wails-ignore-date-selected.jpg) · [Gio 日期](screenshots/pr304-gio-ignore-date-selected.jpg) · [Wails 永久确认](screenshots/pr304-wails-ignore-permanent-cancel.jpg) · [Gio 永久确认](screenshots/pr304-gio-ignore-permanent-cancel.jpg) · [Wails 恢复日](screenshots/pr304-wails-ignore-seven-readback.jpg) · [Gio 恢复日](screenshots/pr304-gio-ignore-seven-readback.jpg) |
| 核对复选框 | 四项待核对的 Harbor Brokerage 会话里，打开整户确认与部分完成后直接聚焦相应复选框。macOS AX 树读到名称、复选框角色及勾选值，Space 往返切换。Escape 回到各自按钮。重开仍为未勾选。SQLite 逐条核对会话、账户、检查项、回执和账务活动，取消前后内容一致。 | [Wails 整户](screenshots/pr304-wails-narrow-ax-whole.jpg) · [Gio 整户](screenshots/pr304-gio-narrow-ax-whole.jpg) · [Wails 部分完成](screenshots/pr304-wails-narrow-ax-finish.jpg) · [Gio 部分完成](screenshots/pr304-gio-narrow-ax-finish.jpg) |

Go 回归另覆盖规则及忽略响应丢失后复用同一命令、并发旧修订拒绝写入、日界线过后的日期拒绝与可继续编辑、快速忽略结束时保留已移开的焦点、归档后自动读回历史，以及长窗体复选框入视口。账务活动、影响明细、持仓与核对关联变动在所有配对只读对照中一致。

## PR #304 布局复验

原生 Wails 包仍使用 `443e13385293a85e716a9f6b0943b5c087986d2e`，Gio 包使用 `5565fdea65ec8723fc6745353ea9e6521322e9c3`。在同一台 Apple Silicon Mac mini 上使用固定 QA 包和简体中文。两端分别从同一份空态和有数据合成账本复制，每次启动前核对路径、签名、内嵌提交和合成标记。两种窗口尺寸和两种主题共 16 次隔离启动。下表 48 张原图及下方 8 张交互原图均保留原始像素。

| 合成样本 | 窗口与主题 | Wails 原图 | Gio 原图 |
| --- | --- | --- | --- |
| 空态 | 1280×800 浅色 | [近期事项](screenshots/pr304-layout-wails-empty-wide-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-empty-wide-light-review.jpg) · [账户核对](screenshots/pr304-layout-wails-empty-wide-light-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-empty-wide-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-empty-wide-light-review.jpg) · [账户核对](screenshots/pr304-layout-gio-empty-wide-light-reconciliation.jpg) |
| 空态 | 1280×800 深色 | [近期事项](screenshots/pr304-layout-wails-empty-wide-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-empty-wide-dark-review.jpg) · [账户核对](screenshots/pr304-layout-wails-empty-wide-dark-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-empty-wide-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-empty-wide-dark-review.jpg) · [账户核对](screenshots/pr304-layout-gio-empty-wide-dark-reconciliation.jpg) |
| 空态 | 900×600 浅色 | [近期事项](screenshots/pr304-layout-wails-empty-narrow-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-empty-narrow-light-review.jpg) · [账户核对](screenshots/pr304-layout-wails-empty-narrow-light-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-empty-narrow-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-empty-narrow-light-review.jpg) · [账户核对](screenshots/pr304-layout-gio-empty-narrow-light-reconciliation.jpg) |
| 空态 | 900×600 深色 | [近期事项](screenshots/pr304-layout-wails-empty-narrow-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-empty-narrow-dark-review.jpg) · [账户核对](screenshots/pr304-layout-wails-empty-narrow-dark-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-empty-narrow-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-empty-narrow-dark-review.jpg) · [账户核对](screenshots/pr304-layout-gio-empty-narrow-dark-reconciliation.jpg) |
| 有数据 | 1280×800 浅色 | [近期事项](screenshots/pr304-layout-wails-populated-wide-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-populated-wide-light-review.jpg) · [账户核对](screenshots/pr304-layout-wails-populated-wide-light-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-populated-wide-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-populated-wide-light-review.jpg) · [账户核对](screenshots/pr304-layout-gio-populated-wide-light-reconciliation.jpg) |
| 有数据 | 1280×800 深色 | [近期事项](screenshots/pr304-layout-wails-populated-wide-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-populated-wide-dark-review.jpg) · [账户核对](screenshots/pr304-layout-wails-populated-wide-dark-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-populated-wide-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-populated-wide-dark-review.jpg) · [账户核对](screenshots/pr304-layout-gio-populated-wide-dark-reconciliation.jpg) |
| 有数据 | 900×600 浅色 | [近期事项](screenshots/pr304-layout-wails-populated-narrow-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-populated-narrow-light-review.jpg) · [账户核对](screenshots/pr304-layout-wails-populated-narrow-light-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-populated-narrow-light-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-populated-narrow-light-review.jpg) · [账户核对](screenshots/pr304-layout-gio-populated-narrow-light-reconciliation.jpg) |
| 有数据 | 900×600 深色 | [近期事项](screenshots/pr304-layout-wails-populated-narrow-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-wails-populated-narrow-dark-review.jpg) · [账户核对](screenshots/pr304-layout-wails-populated-narrow-dark-reconciliation.jpg) | [近期事项](screenshots/pr304-layout-gio-populated-narrow-dark-upcoming.jpg) · [投资复核](screenshots/pr304-layout-gio-populated-narrow-dark-review.jpg) · [账户核对](screenshots/pr304-layout-gio-populated-narrow-dark-reconciliation.jpg) |

- **投资复核**。窄窗验证单行搜索、两列筛选、四个标题操作和全局计数。输入 `Synthetic Layout Stock` 后匹配唯一的待关注标的，保留行内操作。状态下拉按 Escape 后焦点回到入口。空态首次进入可见自动刷新完成、零计数和插图。Go 回归验证服务标为过期时仅自动刷新一次，切换页签或筛选不重复刷新，单个手动入口仍可独立重试并保留筛选。[Wails 搜索](screenshots/pr304-layout-wails-populated-narrow-dark-review-search.jpg) · [Gio 搜索](screenshots/pr304-layout-gio-populated-narrow-dark-review-search.jpg)
- **近期事项**。空态在三个页签上方显示同一说明与「目前没有待处理事项」。有数据样本保留三项待处理和一项可办理产品。窄窗展开「已可办理」，看到 `Synthetic locked product` 和数据说明。两端各有一个标题刷新入口。Gio 的 Sydney Reserve Account 显示 A$12,515.00 缺口，进入同账户读到两笔原币预留。Escape 关闭侧栏，返回后焦点回到「检查预留」。[Wails 滚动](screenshots/pr304-layout-wails-populated-narrow-dark-upcoming-scroll.jpg) · [Gio 滚动](screenshots/pr304-layout-gio-populated-narrow-dark-upcoming-scroll.jpg) · [Gio 返回](screenshots/pr304-layout-gio-populated-narrow-dark-upcoming-return.jpg)
- **账户核对**。账户、币种及归属说明在同一选中卡片。空态样本的账户数从 3/3 切到 2/3，Tab 到原生 AX 复选框后用 Space 恢复 3/3 并保留焦点。Wails 起始流程无开场备注。Gio 保留可选「开场备注」入口，展开后焦点落在实际输入框。两端窄窗均切换「进行中」历史筛选并确认焦点回到选择器。[Gio 开场备注](screenshots/pr304-layout-gio-empty-wide-light-reconciliation-note.jpg) · [Wails 历史](screenshots/pr304-layout-wails-populated-narrow-dark-reconciliation-history.jpg) · [Gio 历史](screenshots/pr304-layout-gio-populated-narrow-dark-reconciliation-history.jpg)

两套源账本和全部 16 份运行副本以考虑 WAL 的 SQLite 只读连接比较。账户及现金、持仓、账务活动和影响明细、预留、产品操作、核对会话和回执、投资规则、忽略、提醒及事件等 26 张表逐行一致。两端首次启动均为默认应用配置增加一条 `app_configuration` 来源修订。空态副本最终读到完成的投资复核发布及零提醒。

Mac 桌面全量测试通过响应式阈值守卫 `TestPagesNameTheirResponsiveThresholds`。以下三项在本轮 Gio 提交和 macOS 同机对照 `443e1338` 均失败。

- `TestPortfolioCatalogActionsTrailAt900x600ShellViewport`
- `TestPortfolioMyHoldingsGroupedAmountsAndCompactNavigation`
- `TestAccountPositionsFilterAndScopedInstrumentHistory`

## 回归命令

以下为 Mac 上运行的定向 Go 测试和本地化测试。包括同一请求在丢失回执后重试、并发更新拒绝旧修订、历史分页独立重试和返回焦点。窄窗历史测试先通过实际滚动露出目标会话，再用键盘打开并保留原断言。

```sh
go -C experiments/gio test -p 4 -mod=readonly -count=1 -timeout=2m ./internal/desktop -run '^(TestPagesNameTheirResponsiveThresholds|TestTask|TestUpcoming|TestCreateMixedReconciliation|TestTermDepositTasks|TestReconciliation|TestHoldingReconciliation|TestHoldingCheck|TestConfirmHoldingAccount|TestReviewRuleEditor)'
go -C experiments/gio test -p 4 -mod=readonly -count=1 ./internal/i18n ./internal/accessibility ./internal/ui
git diff --check
```

## 验收范围

Gio 首次打开投资复核时按服务返回的发布状态决定是否刷新。待发布、未完成或过期时自动刷新一次，已完成的发布直接读取，手动刷新从标题操作触发。规则写入成功后会自动刷新提醒和历史。Gio 规则编辑取消后返回规则列表并恢复原编辑按钮焦点。近期事项继续使用定向产品页和预留侧栏。无障碍使用 macOS AX 树读取复选框角色和状态，并以原生键盘交互复现。VoiceOver 朗读未单独验证。

截图中出现的账户、证券、产品和预留名称均取自隔离合成样本。
