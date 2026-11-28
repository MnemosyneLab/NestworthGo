# Gio 待办核查原生对照

## 环境与证据

2026-11-28，在 Apple Silicon Mac mini（macOS 27.2，SDK 27.2）上以简体中文实测。Wails 对照包为 `443e13385293a85e716a9f6b0943b5c087986d2e`，Gio 最终原生包为 `04647c2ef008a4b19dbf755c22fe36b86cbd0289`。两包均在干净源码上构建并验证签名和内嵌 Git 版本。应用使用固定身份 `com.nestworth.dev` 和 `com.nestworth.gio`，各次启动均校验隔离数据库与设置路径及合成家庭标记。会话和草稿的写入对比在两端独立副本上复现。Gio 首次端到端写入于 `67453156758ecf03eb818365b867ad1b1583eb26`，最终包重跑投资确认和刷新，重新打开并读回账户会话。原图保留 macOS 截图的像素，Wails 窗口内容因边框在 Retina 截图中少 2 像素。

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

## 回归命令

以下为 Mac 上运行的定向 Go 测试和本地化测试。包括同一请求在丢失回执后重试、并发更新拒绝旧修订、历史分页独立重试和返回焦点。窄窗历史测试先通过实际滚动露出目标会话，再用键盘打开并保留原断言。

```sh
go -C experiments/gio test -p 4 -mod=readonly -count=1 -timeout=2m ./internal/desktop -run '^(TestTask|TestUpcoming|TestCreateMixedReconciliation|TestTermDepositTasks|TestReconciliation|TestHoldingReconciliation)'
go -C experiments/gio test -p 4 -mod=readonly -count=1 ./internal/i18n
git diff --check
```

## 仍有差异

Gio 规则页可读条件与暂停或启用，仍缺规则树的原生新建、编辑、归档，以及提醒行就地设定忽略。复核刷新保留显式触发。Gio 到账和条款入口使用已有的定向页面，预留使用已有资金侧栏，原生已验证返回范围和焦点。账户核对的整组和部分完成复选框可用鼠标勾选，在本轮 macOS AX 树中只看到对应文本。

截图中出现的账户、证券、产品和预留名称均取自隔离合成样本。
