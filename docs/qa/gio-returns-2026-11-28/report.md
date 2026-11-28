# Gio 收益分析原生对照

2026-11-28 在 Apple Silicon Mac mini、macOS 27.2 / SDK 27.2 上测试，简体中文、Asia/Singapore、薰衣草强调色。Wails 为最新主线 `b552df1a29efc7e454de5b6d7eaa9f91f0095b1d`，Gio 最终 QA 包为 `4a4e1827ea06d6f6820977cae23c04565dbffe1e`。两个签名包的内嵌源码均显示干净提交，分别使用固定 `com.nestworth.dev` 和 `com.nestworth.gio`。独立的数据库与设置在每次启动前校验。窗口设为 1280×800 或 900×600 内容区，Wails 原图另外包含 31 pt 原生标题栏。

旧报告取自 `d75b6c59` 的 Chromium + Go 与 Linux X11。最新主线的原生 Wails 和 Gio 已复现筛选布局、日历与详情层级及趋势显示的差别。本次重建的有数据样本使用仓库 `complete-usd` 合成种子，起点 2026-10-10，家庭标记 `Analytics QA`，账务查询数值与交接一致。

## 原生截图

下表 48 张原图覆盖两个客户端、两份合成账本和全部尺寸与主题。截图以原始像素保存。空账本显示历史不足或无可用收益状态。

| 样本 | 窗口与主题 | Wails | Gio |
| --- | --- | --- | --- |
| 有数据 | 1280×800 浅色 | [日历](screenshots/qa-wails-populated-1280-light-calendar.jpg) · [趋势](screenshots/qa-wails-populated-1280-light-trend.jpg) · [贡献](screenshots/qa-wails-populated-1280-light-contribution.jpg) | [日历](screenshots/qa-gio-populated-1280-light-calendar.jpg) · [趋势](screenshots/qa-gio-populated-1280-light-trend.jpg) · [贡献](screenshots/qa-gio-populated-1280-light-contribution.jpg) |
| 有数据 | 1280×800 深色 | [日历](screenshots/qa-wails-populated-1280-dark-calendar.jpg) · [趋势](screenshots/qa-wails-populated-1280-dark-trend.jpg) · [贡献](screenshots/qa-wails-populated-1280-dark-contribution.jpg) | [日历](screenshots/qa-gio-populated-1280-dark-calendar.jpg) · [趋势](screenshots/qa-gio-populated-1280-dark-trend.jpg) · [贡献](screenshots/qa-gio-populated-1280-dark-contribution.jpg) |
| 有数据 | 900×600 浅色 | [日历](screenshots/qa-wails-populated-900-light-calendar.jpg) · [趋势](screenshots/qa-wails-populated-900-light-trend.jpg) · [贡献](screenshots/qa-wails-populated-900-light-contribution.jpg) | [日历](screenshots/qa-gio-populated-900-light-calendar.jpg) · [趋势](screenshots/qa-gio-populated-900-light-trend.jpg) · [贡献](screenshots/qa-gio-populated-900-light-contribution.jpg) |
| 有数据 | 900×600 深色 | [日历](screenshots/qa-wails-populated-900-dark-calendar.jpg) · [趋势](screenshots/qa-wails-populated-900-dark-trend.jpg) · [贡献](screenshots/qa-wails-populated-900-dark-contribution.jpg) | [日历](screenshots/qa-gio-populated-900-dark-calendar.jpg) · [趋势](screenshots/qa-gio-populated-900-dark-trend.jpg) · [贡献](screenshots/qa-gio-populated-900-dark-contribution.jpg) |
| 空账本 | 1280×800 浅色 | [日历](screenshots/qa-wails-empty-1280-light-calendar.jpg) · [趋势](screenshots/qa-wails-empty-1280-light-trend.jpg) · [贡献](screenshots/qa-wails-empty-1280-light-contribution.jpg) | [日历](screenshots/qa-gio-empty-1280-light-calendar.jpg) · [趋势](screenshots/qa-gio-empty-1280-light-trend.jpg) · [贡献](screenshots/qa-gio-empty-1280-light-contribution.jpg) |
| 空账本 | 1280×800 深色 | [日历](screenshots/qa-wails-empty-1280-dark-calendar.jpg) · [趋势](screenshots/qa-wails-empty-1280-dark-trend.jpg) · [贡献](screenshots/qa-wails-empty-1280-dark-contribution.jpg) | [日历](screenshots/qa-gio-empty-1280-dark-calendar.jpg) · [趋势](screenshots/qa-gio-empty-1280-dark-trend.jpg) · [贡献](screenshots/qa-gio-empty-1280-dark-contribution.jpg) |
| 空账本 | 900×600 浅色 | [日历](screenshots/qa-wails-empty-900-light-calendar.jpg) · [趋势](screenshots/qa-wails-empty-900-light-trend.jpg) · [贡献](screenshots/qa-wails-empty-900-light-contribution.jpg) | [日历](screenshots/qa-gio-empty-900-light-calendar.jpg) · [趋势](screenshots/qa-gio-empty-900-light-trend.jpg) · [贡献](screenshots/qa-gio-empty-900-light-contribution.jpg) |
| 空账本 | 900×600 深色 | [日历](screenshots/qa-wails-empty-900-dark-calendar.jpg) · [趋势](screenshots/qa-wails-empty-900-dark-trend.jpg) · [贡献](screenshots/qa-wails-empty-900-dark-contribution.jpg) | [日历](screenshots/qa-gio-empty-900-dark-calendar.jpg) · [趋势](screenshots/qa-gio-empty-900-dark-trend.jpg) · [贡献](screenshots/qa-gio-empty-900-dark-contribution.jpg) |

[改动前 Gio 日历](screenshots/baseline-gio-populated-1280-light-calendar.jpg) · [改动前 Gio 趋势](screenshots/baseline-gio-populated-1280-light-trend.jpg) · [改动前 Gio 贡献](screenshots/baseline-gio-populated-1280-light-contribution.jpg)

Gio 较早提交 `fb9414f7e76d46c1ddcd88bb497f2faa57c25d99` 上的宽窗子流程与同一 Wails 包配对。最终提交在窄窗重验现金筛选、账务入口、每日收益率和回焦。

## 流程与回读

| 场景 | 实测结果与原图 |
| --- | --- |
| 日期与年度 | 默认月 2026-11-01–27 为 +US$174.94 和 +0.44%，27/27 天可计算，期间初 US$38,416.02、期间末 US$39,581.01。年度为 +US$593.25 和 +1.59%，49/49 天可计算。节点口径使用所选期间，日历格使用实际网格口径。[Wails 年度](screenshots/qa-wails-populated-1280-light-year.jpg) · [Gio 年度](screenshots/initial-gio-populated-1280-light-year.jpg) |
| 日详情与资产变动 | 筛选 US Brokerage、不含现金、基础货币后，11 月 8 日收益为 +US$183.50 / +5.39%。两端均带同一账户、基础货币、不含现金以及单日日期进入资产变动，读回 +US$183.43 / +0.90% 的净值变化。日详情 Escape 回到该日，跨页返回恢复范围和日历位置，Gio 焦点也回到原日期按钮。Wails 跨页返回的焦点落在页面容器。[Wails 日详情](screenshots/qa-wails-populated-1280-light-filtered-day.jpg) · [Gio 日详情](screenshots/initial-gio-populated-1280-light-filtered-day.jpg) · [Wails 资产变动](screenshots/qa-wails-populated-1280-light-asset-handoff.jpg) · [Gio 资产变动](screenshots/initial-gio-populated-1280-light-asset-handoff.jpg) · [Wails 返回](screenshots/qa-wails-populated-1280-light-asset-back.jpg) · [Gio 返回](screenshots/initial-gio-populated-1280-light-asset-back.jpg) |
| 累计和每日趋势 | 两端默认累计为 +US$174.94。切换收益率后，说明将每日 Modified Dietz 和串联的期间收益率区分开。Gio 用 Tab 聚焦图表、方向键移动到 11 月 3 日并读出 +0.02%；两端展开逐日表，抽查 11 月 1–3 日及期间率。[Wails 每日收益率](screenshots/qa-wails-populated-1280-light-trend-daily.jpg) · [Gio 每日收益率](screenshots/initial-gio-populated-1280-light-trend-daily.jpg) · [Wails 数据表](screenshots/qa-wails-populated-1280-light-trend-table.jpg) · [Gio 数据表](screenshots/initial-gio-populated-1280-light-trend-table.jpg) · [Gio 方向键选点](screenshots/initial-gio-populated-1280-light-trend-keyboard.jpg) |
| AAPL 贡献 | 搜索 AAPL 后打开 +US$194.00 / +6.98%。详情保留 US$12.50 股息与 US$181.50 价格变动、US Brokerage 贡献及覆盖说明。贡献概况为正贡献 +US$212.02、负贡献 −US$37.08、净额 +US$174.94。[Wails 搜索](screenshots/qa-wails-populated-1280-light-contribution-search.jpg) · [Gio 搜索](screenshots/initial-gio-populated-1280-light-contribution-search.jpg) · [Wails 详情](screenshots/qa-wails-populated-1280-light-contribution-detail.jpg) · [Gio 详情](screenshots/initial-gio-populated-1280-light-contribution-detail.jpg) |
| 账务入口与回焦 | 两端均带 11 月 1–27 日、US Brokerage 和 AAPL 进入账务记录。读回 11 月 12 日股息 US$12.50 和 11 月 11 日卖出 3 股 US$615.00。返回保留 AAPL 搜索和原列表位置，Gio 焦点回到 AAPL 行。Wails 跨页返回的焦点落在页面容器。[Wails 账务记录](screenshots/qa-wails-populated-1280-light-ledger-handoff.jpg) · [Gio 账务记录](screenshots/initial-gio-populated-1280-light-ledger-handoff.jpg) · [Wails 返回](screenshots/qa-wails-populated-1280-light-ledger-back.jpg) · [Gio 返回](screenshots/initial-gio-populated-1280-light-ledger-back.jpg) |
| 缺 FX | 含两笔合成活动的 `Synthetic Returns Missing FX`。11 月 2–3 日选原币，摘要 +CN¥7.00 / +7%，2/2 天。10 月 26 日–12 月 6 日的月历使用 USD 基础货币，当前日期只查询至 11 月 27 日。10 月 26 日格子与详情均无收益金额或收益率。日详情调用实际网格口径，Escape 返回原格。[Wails 原币摘要](screenshots/baseline-wails-adverse-900-dark-summary.jpg) · [Gio 原币摘要](screenshots/qa-gio-adverse-900-dark-summary.jpg) · [Wails 本位币网格](screenshots/baseline-wails-adverse-900-dark-grid.jpg) · [Gio 本位币网格](screenshots/qa-gio-adverse-900-dark-grid.jpg) · [Wails 不可用日详情](screenshots/baseline-wails-adverse-900-dark-day.jpg) · [Gio 不可用日详情](screenshots/qa-gio-adverse-900-dark-day.jpg) · [Gio Escape 回到缺值格](screenshots/qa-gio-adverse-900-dark-focus.jpg) |

最终包在 900×600 深色实测金额舍入说明及回焦、年历、日期打开与资产跳转、每日收益率、AAPL 搜索和账务返回。贡献详情中 Tab 从关闭经证据列表到达账务按钮，Enter 打开账务记录。同尺寸 24 个账户的定向回归另验证溢出内容可单独滚动，以及入口可见、可聚焦与原行回焦。[金额舍入](screenshots/qa-gio-populated-900-dark-rounding.jpg) · [年度](screenshots/qa-gio-populated-900-dark-year.jpg) · [日详情](screenshots/qa-gio-populated-900-dark-filtered-day.jpg) · [资产变动](screenshots/qa-gio-populated-900-dark-asset-handoff.jpg) · [日历回焦](screenshots/qa-gio-populated-900-dark-asset-back.jpg) · [每日收益率](screenshots/qa-gio-populated-900-dark-trend-daily.jpg) · [逐日表](screenshots/qa-gio-populated-900-dark-trend-table.jpg) · [AAPL 搜索](screenshots/qa-gio-populated-900-dark-contribution-search.jpg) · [详情定位到入口](screenshots/qa-gio-populated-900-dark-contribution-detail-keyboard.jpg) · [精确流水](screenshots/qa-gio-populated-900-dark-ledger-handoff.jpg) · [列表回焦](screenshots/qa-gio-populated-900-dark-ledger-back.jpg)

## 验证命令

```sh
NESTWORTH_QA_SCENARIO=complete-usd NESTWORTH_QA_ANCHOR=2026-10-10T00:00:00Z NESTWORTH_QA_OUTPUT_DIR="$ISOLATED_SEED" go run ./cmd/analytics-qa-seed
pnpm -C frontend run build
go build -mod=readonly -o "$STAGED_WAILS_QA_BINARY" ./cmd/nestworth
sh experiments/gio/preview-macos.sh --build-only
go -C experiments/gio test -p 4 -mod=readonly -count=1 ./internal/desktop -run '^(TestReturn|TestContribution|TestStage6Paired|TestAssetChanges|TestPortfolio.*(Return|Scope)|TestPagesNameTheirResponsiveThresholds)'
go -C experiments/gio test -p 4 -mod=readonly -count=1 ./internal/i18n ./internal/ui ./internal/accessibility
go test -p 4 -mod=readonly -count=1 ./internal/application -run '^(TestReturnCalendarReportsEffectiveValuationAcrossMonthBounds|TestReturn|TestContribution)'
pnpm -C frontend exec vitest run src/features/insights/ReturnAnalysisPage.test.tsx src/features/insights/ReturnCalendarTab.test.ts src/features/insights/AnalysisFilterBar.test.tsx src/features/insights/ContributionRanking.test.tsx
git diff --check
```

配对运行结束后，用只读 SQLite 对照源账本和运行副本。19 份运行副本的 21 张主要数据表逐行一致，包括账务、影响明细、现金和账户估值、持仓、价格与汇率、核对和回执。有数据样本仍是 18 笔账务、28 条影响明细、3 个持仓。按查询需要补齐的衍生快照单独计数。共享收益测试及 50 项 Wails Vitest 参考测试通过。Mac Gio 桌面全量有三项账户和投资资产失败，均在同机主线对照提交上重现。

- `TestAccountPositionsFilterAndScopedInstrumentHistory`
- `TestPortfolioCatalogActionsTrailAt900x600ShellViewport`
- `TestPortfolioMyHoldingsGroupedAmountsAndCompactNavigation`

最终源码提交通过 23 项收益相关定向回归，以及本地化、UI 与无障碍包。云端工作流按分支公开的 commit SHA 查阅。原生检查使用键盘与 macOS AX 树，VoiceOver 朗读、完整收益序列逐行穷举、所有筛选排列和大数据性能未测。

## 2026-11-29 草稿 #305 补验

本轮固定 Mac QA 包的实际运行提交分别为 Wails `b552df1a29efc7e454de5b6d7eaa9f91f0095b1d` 和 Gio `9c3d29067002e0899fbe7be214809fb7dc1ccd8b`。Gio 包从干净提交构建，校验签名、内嵌 SHA、固定 Bundle ID 和原安装路径后启动。两个窗口使用各自的合成账本副本，简体中文、Asia/Singapore。证据提交仅追加报告和未裁切的原图。

| 窗口 | Wails 原图 | Gio 原图 |
| --- | --- | --- |
| 1280×800 浅色 | [日历](screenshots/pr305-wails-1280-light-calendar.jpg) · [趋势](screenshots/pr305-wails-1280-light-trend.jpg) · [贡献](screenshots/pr305-wails-1280-light-contribution.jpg) | [日历](screenshots/pr305-gio-1280-light-calendar.jpg) · [趋势](screenshots/pr305-gio-1280-light-trend.jpg) · [贡献](screenshots/pr305-gio-1280-light-contribution.jpg) |
| 900×600 深色 | [日历](screenshots/pr305-wails-900-dark-calendar.jpg) · [趋势](screenshots/pr305-wails-900-dark-trend.jpg) · [贡献](screenshots/pr305-wails-900-dark-contribution.jpg) | [日历](screenshots/pr305-gio-900-dark-calendar.jpg) · [趋势](screenshots/pr305-gio-900-dark-trend.jpg) · [贡献](screenshots/pr305-gio-900-dark-contribution.jpg) |

- **文案与范围**。日期快捷项和周期按钮使用 Wails 的称呼，包括「1 天」「最近 1 周」「全部历史」和「上一周期」。贡献使用「分组方式」「按投资标的」「按资产类别」与「贡献金额从高到低」等文案。现金保留货币提示，例如「现金 · AUD」，并统一账务记录提示。股票和 ETF 保留可读名称。两端 11 月 1–28 日为 +US$174.94 和 +0.44%，28/28 天可计算。
- **趋势**。收益页启用浅色面积，并在 24 个及以上观测值时隐藏连续序列的普通点。短序列、孤立点、估算点、悬停和键盘选中仍保留点标记。1280 浅色用 Tab 聚焦图表后，方向键读出 11 月 2 日 +US$13.33。900 深色验证每日 Modified Dietz 与串联期间收益率仍分别说明。Gio 保留紧凑日期刻度及独立的刻度密度。[Wails 绘图区](screenshots/pr305-wails-1280-light-trend-chart.jpg) · [Gio 绘图区](screenshots/pr305-gio-1280-light-trend-chart.jpg) · [Wails 深色绘图区](screenshots/pr305-wails-900-dark-trend-chart.jpg) · [Gio 深色绘图区](screenshots/pr305-gio-900-dark-trend-chart.jpg) · [Gio 方向键选中](screenshots/pr305-gio-1280-light-trend-selected.jpg) · [Gio 每日收益率](screenshots/pr305-gio-900-dark-trend-daily.jpg)
- **贡献排行与账务**。右侧金额按原始十进制金额的正负着色。1280 浅色的短标签留位缩小，原图中 AAPL 柱起点约在 x807，Wails 约在 x744。长中文标签需要时保留原宽度，窄窗沿用原布局。现金类别在两端均为 −US$31.43 / −0.09%，含三个账户。两端进入 11 月 1–28 日的账务记录，Gio 显示已加载 4 条。本轮两端均抽查首屏手续费和股息，Gio 返回后恢复分组、滚动位置和原现金行焦点。[Wails 宽窗排行](screenshots/pr305-wails-1280-light-ranking.jpg) · [Gio 宽窗排行](screenshots/pr305-gio-1280-light-ranking.jpg) · [Wails 资产类别](screenshots/pr305-wails-900-dark-cash-ranking.jpg) · [Gio 资产类别](screenshots/pr305-gio-900-dark-cash-ranking.jpg) · [Wails 现金拆解](screenshots/pr305-wails-900-dark-cash-detail.jpg) · [Gio 现金拆解](screenshots/pr305-gio-900-dark-cash-detail.jpg) · [Wails 账务记录](screenshots/pr305-wails-900-dark-cash-ledger.jpg) · [Gio 账务记录](screenshots/pr305-gio-900-dark-cash-ledger.jpg) · [Gio 原现金行回焦](screenshots/pr305-gio-900-dark-cash-back.jpg)
- **缺 FX 与缺估值**。11 月 2–3 日原币仍显示 +CN¥7.00 / +7%（2/2），月历回退至 USD，10 月 26 日详情金额和收益率都不可用。恢复组合默认范围后，11 月 1 日的趋势线留出断点，表格和同日日详情均显示暂无估值。相邻的 11 月 2 日在趋势读数中仍为 +US$0.70。[原币与网格回退](screenshots/pr305-gio-adverse-900-dark-summary.jpg) · [10 月 26 日详情](screenshots/pr305-gio-adverse-900-dark-day.jpg) · [趋势断点](screenshots/pr305-gio-adverse-900-dark-trend-gap.jpg) · [表格缺值](screenshots/pr305-gio-adverse-900-dark-trend-gap-table.jpg) · [11 月 1 日详情](screenshots/pr305-gio-adverse-900-dark-trend-gap-day.jpg)

最终运行提交通过 Mac 上 19 项 Gio 桌面定向测试、29 项共享收益定向测试及本地化、图表和无障碍包。五份本轮运行副本的 21 张主要数据表与各自的源账本逐行一致。现有跨页和缺 FX 回归保持通过。 首轮 GitHub Linux 的日详情回归未发出读取请求。测试现按实际视口滚动并核对指针命中后点击，继续验证原有的网格请求、缺值、快捷键和回焦。本轮原生包及原图仍对应上方的运行提交。

```sh
sh experiments/gio/preview-macos.sh --build-only
go -C experiments/gio test -p 4 -mod=readonly -count=1 ./internal/desktop -run '^(TestReturn|TestContribution|TestStage6Paired.*(Contribution|Return|Analysis)|TestPagesNameTheirResponsiveThresholds)'
go -C experiments/gio test -p 4 -mod=readonly -count=1 ./internal/i18n ./internal/ui/charts ./internal/accessibility
go test -p 4 -mod=readonly -count=1 ./internal/application -run '^(TestReturn|TestContribution)'
```
