# Gio 资产变动原生验收 · 2026-11-29

本轮从含 #305 的 `origin/main` 开始。先用当前主干重现 11 月 28 日对照材料里的差异，再验证修复。旧材料来自 Linux Gio 和浏览器里的 Wails，以下实测来自 Mac mini 的本机窗口。改动覆盖资产趋势、变化原因、分类统计及其账务和收益分析入口。两端继续读取同一套财务归因、估值与收益率计算。

## 运行环境

| 客户端和阶段 | 二进制源码 SHA |
| --- | --- |
| Wails 参考端及对应 Gio 基线 | `1b548bc47cd26b5ec98ef0148ba963650b5d5a2c` |
| Gio 页面、图表、两种尺寸和缺值验证 | `2b82617f6990c9adabc4556f1a99fc83935ba7be` |
| Gio 账务返回修复、固定日期配对及另一组尺寸·外观复测 | `24b58838893bf517b9e74cc37a93454264f23e9c` |

系统为 macOS 27.2（26B123）、ARM64，原生包的 Go 工具链为 1.27.4。固定测试路径为 `/private/tmp/nestworth-299-native.YWrFAF/Nestworth.app`（`com.nestworth.dev`）及 `/private/tmp/nestworth-299-native.YWrFAF/Nestworth Gio.app`（`com.nestworth.gio`）。打包、签名检查和原生交互分开进行。每次启动前核对实际 Bundle ID、签名、二进制 SHA、合成家庭标记及两个数据路径。正式应用和真实账本未参与。

完整样本 `Analytics QA` 有 18 笔活动、3 项持仓、138 条证券报价和 92 条汇率记录。空样本为 `Synthetic Returns Empty`。缺值样本 `Synthetic Asset Coverage QA` 通过应用测试夹具和 SQLite 生成，含部分覆盖、缺报价、暂估 NAV 和负债账户。每个客户端、尺寸、外观使用独立的数据库和设置副本。简体中文、USD、本地历史时区 Asia/Singapore、周一开周。完整原图、AX 回读、测试包及合成账本存于本机 `/private/tmp/nestworth-299-native.YWrFAF/asset-changes/`。`screenshots/` 中的 JPEG 为未裁切的原始窗口捕获。

## 完整样本

在「资产变动」选择投资组合、基础货币 USD、包含现金，日期从 2026-11-01 起。当时原生默认截止 11 月 28 日。两端在原生窗口把截止日固定至 11 月 27 日，用相同输入复核旧范围。两个截止日的摘要金额一致。

| 路径 | 原生结果 |
| --- | --- |
| 资产趋势 | 两端期初 US$38,416.02、期末 US$39,581.01、净变动 +US$1,164.99、区间变化率 +3.03%。说明明确净值变化包含资金进出，与投资收益率的口径不同。 |
| 周与月 | 基线 Gio 周表首行是 11/01。修复后两端首行均为 10/26，首绘图点仍在范围内 11/01，读数 US$38,422.66、独立参考行情日 11/01。两端把区间改为 11/12–11/27 后，月表键为 2026-11，首图点仍在范围内 11/12，数值 US$39,581.01、独立参考行情日 11/23。 |
| 筛选 | 改选「账户」时，两端都先提示选择具体账户。选 US Brokerage、原生货币及关闭现金后，折叠摘要为「原生货币 · 不含现金」。两端实测 AUD 币种过滤和 AAPL 标的范围，后者的价格归因均为 +US$181.50。原生估值回退提示和账户排除现金后的 +US$1,203.88 / +5.83% 一致。两端的「最近 1 周」和向前切换一周得到 11/22–11/28 及 11/15–11/21。原生币种切换沿用共享服务的估值规则。 |
| 变化原因 | 两端「价格变动」为 +US$193.84。详情按投资标的显示 AAPL +US$181.50、QQQ +US$11.50、ES3 +US$0.84，也可读取按账户分解。由详情进入收益分析，再返回资产变动，日期与筛选保留，Gio 恢复原图表或明细行的价格入口焦点。 |
| 分类统计 | 两端走过收入、支出、费用、投资收益及股息与利息。完整样本单独的收入及支出无记录，费用 -US$9.95、投资收益 +US$162.44、股息与利息 +US$12.50。股息与利息 → AAPL → US Brokerage → 11/12 现金分红 +US$12.50。进入账务记录后，两端回执显示同一明细。关闭回执，两端列表保留 US Brokerage、AAPL 和同日范围，实际只看到一笔记录。准确打开回执由活动标识决定。底层列表仍是账户、标的和日期组合筛选，遇到同日同账户同标的的其他记录也可能出现。 |
| 返回与键盘 | 旧 Gio 候选版在账务表头返回时会追加一次访问，造成返回链多一步。最终包关闭回执后焦点回原账务行，再按标题栏返回一次，恢复「股息与利息」列表和 AAPL 入口焦点。定向回归用长内容检查原滚动位置。900×600 深色窗的抽屉关闭按钮先获焦。浅色窄窗用 Tab 聚焦账务入口，Escape 后回原 AAPL 行。 |

| 页面和原图 | Wails | Gio |
| --- | --- | --- |
| 1280×800 浅色 | [趋势](screenshots/baseline-wails-1280-light-trend.jpg) · [原因](screenshots/baseline-wails-1280-light-drivers.jpg) · [分类](screenshots/baseline-wails-1280-light-categories.jpg) | [趋势](screenshots/fixed-gio-1280-light-trend.jpg) · [原因](screenshots/fixed-gio-1280-light-drivers.jpg) · [分类](screenshots/fixed-gio-1280-light-categories.jpg) |
| 900×600 深色 | [趋势](screenshots/baseline-wails-900-dark-trend.jpg) · [原因](screenshots/baseline-wails-900-dark-drivers.jpg) · [分类](screenshots/baseline-wails-900-dark-categories.jpg) | [趋势](screenshots/fixed-gio-900-dark-trend.jpg) · [原因](screenshots/fixed-gio-900-dark-drivers.jpg) · [分类](screenshots/fixed-gio-900-dark-categories.jpg) |
| 1280×800 深色 | [趋势](screenshots/baseline-wails-1280-dark-trend.jpg) | [趋势](screenshots/final-gio-1280-dark-trend.jpg) |
| 900×600 浅色 | [趋势](screenshots/baseline-wails-900-light-trend.jpg) | [趋势](screenshots/final-gio-900-light-trend.jpg) |
| 期首日期与行情日 | [周表](screenshots/baseline-wails-1280-light-week.jpg) · [截断月](screenshots/final-wails-1280-light-month-clamped.jpg) | [修复前周表](screenshots/baseline-gio-1280-light-week.jpg) · [修复后周表](screenshots/fixed-gio-1280-light-week.jpg) · [截断月](screenshots/final-gio-1280-light-month-clamped.jpg) |
| 固定旧范围 11/01–11/27 | [趋势](screenshots/final-wails-1280-light-fixed-nov27.jpg) | [趋势](screenshots/final-gio-1280-light-fixed-nov27.jpg) |
| 筛选和现金摘要 | [账户、估值和现金筛选](screenshots/baseline-wails-1280-light-filters.jpg) · [AUD](screenshots/final-wails-1280-light-currency-aud.jpg) · [AAPL 范围](screenshots/final-wails-1280-light-instrument-aapl.jpg) | [不含现金](screenshots/fixed-gio-1280-light-filters-collapsed.jpg) · [AUD](screenshots/final-gio-1280-light-currency-aud.jpg) · [AAPL 范围](screenshots/final-gio-1280-light-instrument-aapl.jpg) |
| 价格拆解和收益分析往返 | [详情](screenshots/baseline-wails-1280-light-price-detail.jpg) · [收益分析](screenshots/baseline-wails-1280-light-price-to-returns.jpg) | [详情](screenshots/fixed-gio-1280-light-price-detail.jpg) · [收益分析](screenshots/fixed-gio-1280-light-price-to-returns.jpg) · [返回原价格入口](screenshots/fixed-gio-1280-light-price-back.jpg) |
| 分红与账务往返 | [回执](screenshots/baseline-wails-1280-light-dividend-ledger.jpg) · [返回](screenshots/baseline-wails-1280-light-dividend-back.jpg) | [回执](screenshots/final-gio-1280-light-dividend-ledger.jpg) · [关闭后的账务范围](screenshots/final-gio-1280-light-dividend-ledger-scoped.jpg) · [返回分类](screenshots/final-gio-1280-light-dividend-back.jpg) |
| 窄窗键盘 | | [详情起始焦点](screenshots/fixed-gio-900-dark-dividend-keyboard.jpg) · [Escape 回焦](screenshots/fixed-gio-900-dark-dividend-escape.jpg) · [900×600 浅色键盘到直接入口](screenshots/final-gio-900-light-dividend-action-focus.jpg) |

1280×800 深色和 900×600 浅色另走过原因与分类页签，完整三页配对原图及 AX 回读保留在本机原始捕获目录。

## 空态和缺数据

空样本在两端 900×600 深色的三个页签均可切换，可见数据不足引导，没有意外金额。缺值样本使用 1280×800 浅色在两端测试。覆盖提示在两端使用本地化状态和原因，Gio 在数据表与键盘选中的详情显示对应覆盖。

| 场景 | 复现与实际结果 | Wails 原图 | Gio 原图 |
| --- | --- | --- | --- |
| 空账本 | 打开三个页签。趋势没有数值，变化原因和分类有各自的空态。 | [趋势](screenshots/empty-wails-900-dark-trend.jpg) | [趋势](screenshots/empty-gio-900-dark-trend.jpg) |
| 收益率 1/3 | 日期 08/04–08/06，更多筛选选账户 `Synthetic Asset Minority`，关闭现金，选择收益率及周或月。只有 08/06 可计算，周与月均无图点。Gio 的表格和期间汇总读出「收益率覆盖不完整」及 1/3。此样本没有可聚焦的图点。 | [周](screenshots/coverage-wails-1280-light-week-1of3.jpg) | [周](screenshots/coverage-gio-1280-light-week-1of3.jpg) |
| 收益率 2/3 | 同一范围改选 `Synthetic Asset Majority`，08/05 +10%、08/06 +20%，周与月均绘几何连结 +32%。Gio 的表格和图点 AX 读数同时保留部分覆盖及 2/3。周首点在 08/04、表格为 08/03，月首点在 08/04、表格为 2026-08。 | [月](screenshots/coverage-wails-1280-light-month-2of3.jpg) | [月](screenshots/coverage-gio-1280-light-month-2of3.jpg) |
| 有金额但覆盖不完整 | 同一多数账户及日期改选价格变动、周。两端保留 US$32.00。Gio 的数据表和图点读数给出日期信息不完整，Tab 进入图表可读同样的状态。 | [部分金额](screenshots/coverage-wails-1280-light-partial-price.jpg) | [键盘读数](screenshots/coverage-gio-1280-light-partial-price-keyboard.jpg) |
| 完全缺值和值为零 | 同一账户选择价格变动，08/01–08/03 的周桶无金额和图点。08/07 切日粒度得到真正的 US$0.00。 | [缺失](screenshots/coverage-wails-1280-light-missing-price.jpg) · [零](screenshots/coverage-wails-1280-light-true-zero.jpg) | [缺失](screenshots/coverage-gio-1280-light-missing-price.jpg) · [零](screenshots/coverage-gio-1280-light-true-zero.jpg) |
| 已知小计与暂估行情 | 选 `Synthetic Asset Valuation`、含现金、08/10–08/24，指标净值、日粒度。08/10 已知 US$45.25、总额缺失，图有断点。08/24 暂估 US$102.75，参考行情日 08/23。Gio 图点 AX 及数据表保留独立证据日。 | [数据表](screenshots/coverage-wails-1280-light-known-and-provisional-table.jpg) | [键盘读数](screenshots/coverage-gio-1280-light-provisional-keyboard.jpg) |
| 负债符号 | 选 `Synthetic Asset Debt`，08/10–08/24、周、总负债。两端显示 -US$12.50，估值仍来自同一账户金额。 | [负债](screenshots/coverage-wails-1280-light-debt.jpg) | [负债](screenshots/coverage-gio-1280-light-debt.jpg) |

## 差异和验证范围

- Gio 保留原生图表的键盘、窗口标题栏和焦点机制。表格把每个收益率桶的可计算天数和状态并列。Wails 表格显示缺口原因，期间明细保留自己的天数说明。两端使用同一个覆盖阈值和精确值。
- 股息账务的目标回执精确到活动。关闭后的列表保留本次实际可验证的筛选粒度。变化原因的标的和账户数值是归因分解，保留按筛选后的期间进入收益分析的入口。
- 原生通过 AX 和键盘核对，未完整覆盖 VoiceOver 朗读、四种语言的原生矩阵、线上缺数或当日未闭市日期。实验阶段 7 和其他页面未纳入视觉改造。

## 检查

- 本机 macOS 在 `24b58838` 通过 Gio 资产变动定向用例、图表／本地化／辅助功能支持包及共享应用趋势回归。命令以 `go -C experiments/gio test -mod=readonly -count=1` 运行对应的 `./internal/desktop`、`./internal/ui/charts`、`./internal/i18n`、`./internal/accessibility`，另运行 `go test -count=1 ./internal/application -run 'TestAssetTrend'`。
- 本机完整 Gio 命令 `go -C experiments/gio test -mod=readonly -count=1 ./...` 有两项失败。独立干净的 `1b548bc4` 用相同主机和测试复现 `TestMacThemeMixedScriptFontFallback` 及 `TestPortfolioMyHoldingsGroupedAmountsAndCompactNavigation`，坐标和字体断言相同。资产变动定向检查通过。
- 两端退出后复查 15 份已运行的合成复制品。使用 SQLite 只读连接（有 WAL 时读入 WAL）比对 34 张权威表的排序行数和 SHA-256，活动、持仓、余额、报价、汇率等均无差异。差异只出现在派生日估值快照及其明细。复现用 `python3 fixtures/readback.py STAGE KIND PROFILE...`，输出保存在本机任务目录的 `native-readback/`。

## 2026-11-29 筛选与紧凑布局补验

草稿 #306 的源分支从 `b1f3be449a3216b95ec7c70d356fe1af7c19a6a3` 继续。Mac mini 使用上面两个固定 QA 包和新的合成账本副本。Wails 对照仍为 `1b548bc47cd26b5ec98ef0148ba963650b5d5a2c`，Gio 首轮布局和流程验证为 `ff6996d68f5000db287a226156f2cc5af63d640d`，最终舍入弹层和布局复测为 `ca5aac3f9c829876a1e2c2d0806540b06e6d728d`。每次启动核对签名、包名和 Bundle ID、干净的二进制源码 SHA、数据库及设置路径和合成家庭标记。编译与运行分开。

- 资产变动和收益分析复用同一套筛选工具栏和金额舍入说明。资产变动首行是范围、起止日期、恢复默认值和说明入口，再下方为日期快捷项及一行可折叠摘要。关闭现金后收起仍显示「基础货币（USD） · 不含现金」。资产变动保留可搜索的账户和标的范围。
- 两个尺寸的趋势图卡标题行容纳「粒度」与「指标」，图区上方显示实际范围。1280 浅色趋势摘要为四列，900 深色为两行两列。两端均为 +US$1,164.99 / +3.03%，公式说明和金额不变。分类选择框贴近说明，空态保留标题和下一步。归因说明放在图上，原生 AX 读回一条说明。
- 两页原生实走 Tab 到舍入、Return 打开、AX 读出舍入正文、Escape 回到图标。Gio 的弹层有可聚焦的「关闭」，Wails 弹层布局沿用自身实现。900 深色窗折叠及展开时，资产变动弹层均位于筛选区下方，日期导航和筛选保持可见。弹层打开时可能临时盖住摘要右侧，Escape 可退回说明按钮。收益分析沿用原位置。趋势粒度选择后回原控件，价格归因进入收益分析后回原价格行，窄窗分类从账务入口 Escape 后回 AAPL 行。重新打开并进入 11/12 08:00 的精确股息回执，返回仍显示同一日期、账户和标的的一条账务，焦点回原账务行，再返回到 AAPL 行。
- 复跑独立空账本的粒度、空态和分类。缺值账本中 2/3 仍绘制 +32%，1/3 无图点并读出覆盖原因。完整样本首周表键仍为 10/26，图点和行情日仍为 11/1，US$38,422.66。财务计算、自然周/月主键、证据日和缺值判定沿用上一轮。

| 原生场景 | Wails 未裁切原图 | Gio 未裁切原图 |
| --- | --- | --- |
| 1280×800 浅色三个页签 | [趋势](screenshots/compact-wails-1280-light-trend.jpg) · [归因](screenshots/compact-wails-1280-light-driver-chart.jpg) · [分类](screenshots/compact-wails-1280-light-categories.jpg) | [趋势](screenshots/compact-final-gio-1280-light-trend.jpg) · [归因](screenshots/compact-final-gio-1280-light-driver-chart.jpg) · [分类](screenshots/compact-final-gio-1280-light-categories.jpg) |
| 900×600 深色三个页签 | [趋势](screenshots/compact-wails-900-dark-trend.jpg) · [归因](screenshots/compact-wails-900-dark-driver-chart.jpg) · [分类](screenshots/compact-wails-900-dark-categories.jpg) | [趋势](screenshots/compact-final-gio-900-dark-trend.jpg) · [归因](screenshots/compact-final-gio-900-dark-driver-chart.jpg) · [分类](screenshots/compact-final-gio-900-dark-categories.jpg) |
| 900×600 资产变动舍入、避让和回焦 | [打开](screenshots/compact-wails-900-dark-asset-rounding.jpg) · [Escape](screenshots/compact-wails-900-dark-asset-rounding-escape.jpg) | [折叠筛选](screenshots/compact-final-gio-900-dark-asset-rounding.jpg) · [展开筛选](screenshots/compact-final-gio-900-dark-asset-expanded-rounding.jpg) · [Escape](screenshots/compact-final-gio-900-dark-asset-rounding-escape.jpg) |
| 900×600 收益分析舍入 | [打开](screenshots/compact-wails-900-dark-returns-rounding.jpg) | [打开](screenshots/compact-final-gio-900-dark-returns-rounding.jpg) · [Escape](screenshots/compact-final-gio-900-dark-returns-rounding-escape.jpg) |
| 900×600 现金摘要 | [不含现金](screenshots/compact-wails-900-dark-cash-collapsed.jpg) | [不含现金](screenshots/compact-final-gio-900-dark-cash-collapsed.jpg) |
| Gio 流程回读 | 参见上轮配对 | [自然周](screenshots/compact-gio-1280-light-week.jpg) · [归因返回](screenshots/compact-gio-1280-light-price-back.jpg) · [股息原行焦点](screenshots/compact-gio-900-dark-aapl-ledger-back.jpg) |
| Gio 账本边界 | 参见上轮配对 | [空态换周](screenshots/compact-gio-900-dark-empty-week.jpg) · [2/3 周](screenshots/compact-gio-1280-light-coverage-2of3.jpg) · [1/3 周](screenshots/compact-gio-1280-light-coverage-1of3.jpg) |

布局保留 Gio 的原生标题栏、字体和图表轴，关闭控件保留键盘焦点。补验原图与 AX 回读存于本机 `/private/tmp/nestworth-299-native.YWrFAF/asset-changes/compact-raw/`。本轮覆盖简中、AX 和真实键盘操作，错误及加载切换由定向夹具重现。未重跑 VoiceOver、多语言原生矩阵或线上故障场景。

补验共比对 8 份已运行的隔离账本及各自基线。SQLite 只读验收覆盖 34 张权威表，全部相同。派生估值快照另计。原生只读比对命令为 `python3 fixtures/readback.py compact complete wails-1280-light wails-900-dark gio-1280-light gio-900-dark`，空态、缺值与 `compact-final` 使用各自配置。

Mac 在最终 Gio 运行源码上通过 32 项桌面定向用例，以及图表、本地化、辅助功能和默认弹层位置回归。共享 Go 服务的 6 项资产趋势回归通过。命令如下。

```sh
go -C experiments/gio test -mod=readonly -count=1 ./internal/desktop -run 'Test(Asset|Stage6Paired|ReturnAnalysis|ReturnTrendChart|ReturnCalendarUsesEffectiveGridBasisForUnavailableDay|AnalysisDateShortcutsMatchCivilRanges|HistoryFiltersAndDetailsMatchWailsAndPreserveVisits|HistoryBackAndForwardIgnoreAnObsoleteDetail)'
go -C experiments/gio test -mod=readonly -count=1 ./internal/ui/charts ./internal/i18n ./internal/accessibility
go -C experiments/gio test -mod=readonly -count=1 ./internal/ui -run '^TestPopoverPlacement'
go test -count=1 ./internal/application -run TestAssetTrend
```

首轮 Linux 全量发现分类的响应宽度需要命名，且收益日历旧夹具的滚轮事件未把目标日期滚进视口。后续提交命名原阈值并直接设置夹具的滚动位置。真实点击命中、缺值、汇率口径和回焦断言继续执行。运行 `go -C experiments/gio test -mod=readonly -count=1 ./internal/desktop -run 'Test(PagesNameTheirResponsiveThresholds|ReturnCalendarUsesEffectiveGridBasisForUnavailableDay)'`。 [首轮 Linux 日志](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46172191427/job/141062862657)
