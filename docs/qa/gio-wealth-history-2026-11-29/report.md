# Gio 资产回溯原生验收 · 2026-11-29

在 Mac mini（Apple Silicon，macOS 27.2 / 26B123，Go 1.27.4）运行独立签名的测试包。Wails 和修复前的 Gio 使用主干 `ab51751381e46c9623c0cceb6ccff11303df4f5b`，修复后 Gio 使用 `a896d16c1dc9405466817cb5a85c3010944e0e73`。包内 Go 构建信息均为 `vcs.modified=false`。本验收提交只包含报告和截图。

固定测试包为 `Nestworth.app`（`com.nestworth.dev`）与 `Nestworth Gio.app`（`com.nestworth.gio`）。构建与启动分别执行，每次启动前检查签名、身份、提交、数据库与设置的实际路径，以及合成家庭 `Analytics QA`。尺寸为应用设置的 1280×800 与 900×600 逻辑像素。原始截图保留 Retina 缩放和 macOS 窗口边框。配对使用简体中文、相同浅紫色主题、ISO 日期与 Asia/Singapore。数据由仓库的 `analytics-qa-seed` 命令生成，两端各用独立 SQLite 副本。

## 原生结果

| 验收 | 复现和结果 | 原始截图 |
| --- | --- | --- |
| 修复前对比残留 | 打开 Gio 资产回溯，单击双期对比。日期 B 变为 11 月 28 日，仍保留单日 US$38,416.02 和资产结构圆环。 | [修复前 Gio](screenshots/before-gio-1280-light-compare-stale.jpg) |
| 单日和一次切换 | 两端默认单日 2026-10-31 都显示 US$38,416.02。只点一次双期对比，无需再按读取。变化概览显示 A 2026-10-31 US$38,416.02、B 2026-11-28 US$39,581.01、净资产和资产变化 +US$1,164.99。单日圆环退出。 | [Wails 单日](screenshots/wails-1280-light-single.jpg) · [Gio 单日](screenshots/gio-1280-light-single.jpg) · [Wails 对比](screenshots/wails-1280-light-compare.jpg) · [Gio 对比](screenshots/gio-1280-light-compare.jpg) |
| 尺寸和主题 | 完整 USD 场景每端验证四组尺寸与主题。Gio 日期控件和可选日期放进同一个面板，读取时间显示在金额上方。Gio 将标签放在异步结果上方，读取期间按钮位置稳定。900 窄窗可滚动到核对和证据行。 | [1280 深 Wails](screenshots/wails-1280-dark-compare.jpg) · [1280 深 Gio](screenshots/gio-1280-dark-compare.jpg) · [900 浅 Wails](screenshots/wails-900-light-compare.jpg) · [900 浅 Gio](screenshots/gio-900-light-compare.jpg) · [900 深 Wails](screenshots/wails-900-dark-compare.jpg) · [900 深 Gio](screenshots/gio-900-dark-compare.jpg) |
| 交换、键盘和刷新 | 900 深色，交换后日期互换，显示 -US$1,164.99。再交换，打开 B 日期，用左方向键和 Return 选 11 月 27 日。11 月 29 日未结束且禁用。结果自动读取，焦点回到 B，Tab 到「前一天」。刷新仍读取所选 B。日期对比当前显示独立的「本次读取的当前状态」。 | [Wails 交换](screenshots/wails-900-dark-swapped.jpg) · [Gio 交换](screenshots/gio-900-dark-swapped.jpg) · [Gio 键盘日期](screenshots/gio-900-dark-keyboard-date.jpg) · [Gio 对比当前](screenshots/gio-900-light-vs-current.jpg) |
| 分类、账户、走势 | 查看分类比较和三个合成账户。Gio 在账户明细打开 AUD Cash 的估值详情，保留 A/B 日期，Escape 回到原「估值详情」按钮。走势两端用 10 月 31 日至 11 月 28 日，两端图表和每日数据读数一致。Wails 从双期窗口启用走势，Gio 保留独立的走势日期和「加载日期范围」。Gio 走势日期选择器按 Escape 回到原日期按钮。 | [Wails 分类](screenshots/wails-1280-light-category.jpg) · [Gio 分类](screenshots/gio-1280-light-category.jpg) · [Wails 账户](screenshots/wails-1280-light-accounts.jpg) · [Gio 账户](screenshots/gio-1280-light-accounts.jpg) · [Gio 详情](screenshots/gio-1280-light-account-detail.jpg) · [Wails 走势](screenshots/wails-1280-light-trend-data.jpg) · [Gio 走势](screenshots/gio-1280-light-trend-data.jpg) |
| 完整对账 | 有依据贡献 +US$1,164.99，未解释残差 US$0.00。Gio「核对依据」详情保留精确贡献，股息 12.5、外部资金 1000、费用 −9.94167、期初敞口汇率影响 −31.415449、估值变化 193.8448308，单位 USD。Escape 回到「核对依据」。 | [Gio 对账依据](screenshots/gio-1280-dark-reconciliation.jpg) |
| 缺估值和已知小计 | 缺汇率 AUD 库，10 月 31 日净资产及资产各显示已知 A$18,300.00 和 5 项未估值，负债确实为 A$0.00。11 月 28 日为 A$59,719.83，缺失侧的完整总额和净变化均不可用，净资产核对残差也不可用。 | [修复前 Gio](screenshots/before-gio-1280-light-missing.jpg) · [Wails 单日](screenshots/wails-missing-1280-light-single.jpg) · [Gio 单日](screenshots/gio-missing-1280-light-single.jpg) · [Wails 窄窗对比](screenshots/wails-missing-900-dark-compare.jpg) · [Gio 窄窗覆盖提示](screenshots/gio-missing-900-dark-coverage.jpg) |
| 指定端点证据 | 「查看账户依据」直达 SG Brokerage 的 2026-10-31 AUD/SGD 缺汇率证据。1280 浅色验收单日，900 深色验收双期。交换后提示和入口移动到 B，仍打开同一个日期和账户。Escape 回到原 A/B 入口。 | [Wails 单日](screenshots/wails-missing-1280-light-evidence.jpg) · [Gio 单日](screenshots/gio-missing-1280-light-evidence.jpg) · [Wails A 端](screenshots/wails-missing-900-dark-evidence.jpg) · [Gio A 端](screenshots/gio-missing-900-dark-evidence.jpg) · [Gio 交换](screenshots/gio-missing-900-dark-swapped.jpg) · [Gio B 端](screenshots/gio-missing-900-dark-B-evidence.jpg) |

## 精确值和写入复核

服务直读 Gio 使用的分析入口及 Wails facade，确认 USD 精确端点为 38416.0175958 和 39581.0053076，变化 1164.9877118，残差 0。AUD 缺汇率案例有 7 项计入范围，其中 2 项完成估值、5 项缺汇率。10 月 31 日已知小计为 18300，11 月 28 日完整值为 59719.82576，净资产变化和残差均为空。

关闭后只读对比 14 个原生 QA 副本的 schema 和 77 张表。账务事件、余额、行情、汇率和账户数据均未改动。两端均按现有启动行为初始化一次 `app_configuration`，更新相应的两个来源修订表，并维护三张日快照表。日快照从 45 到 50，明细从 276 到 311，各副本结果一致。

## 自动化和边界

- Gio 相关桌面测试、响应式守卫、配对分析回归、图表、i18n 和可访问性测试通过。新用例在真实壳层验证单次切换、窄窗首屏、交换及改期，用受控响应验证过期成功及错误丢弃、无效日期，以及同日期刷新失败后的标记和重试。
- Go 历史概览／走势服务测试通过。精确值与合成 SQLite 读回另行核对。
- 异步失败和过期响应由自动化注入。Mac 原生覆盖了正常读取和显式刷新；缺估值采用合成缺汇率数据。独立 Linux 云端 UI 复验交给协调者。本轮未采集耗时对比。

## #307 云端复核后的文案补验

修订后的 Mac Gio 包使用 `2d84007c9295fef07ed5e395878f6a43119378d0`，沿用固定测试包身份和路径。独立云电脑在 `8f3859cf0` 的缺汇率样本中测到 4 项未估值，本次沿用 Mac 的合成库，测到 5 项。

| 原生场景 | 结果 | 原始截图 |
| --- | --- | --- |
| 900×600 深色缺汇率，简中与英文 | 单击双期对比。净资产和资产各显示已知 A$18,300.00、5 项未估值及「变化 B − A · 未知 / Change B − A · Unknown」。完整端为 A$59,719.83，负债变动仍为 A$0.00。 | [简中](screenshots/copy-gio-zh-900-dark-missing.jpg) · [英文](screenshots/copy-gio-en-900-dark-missing.jpg) |
| 900×600 深色完整样本，简中与英文 | 净资产与资产仍显示 +US$1,164.99。卡片下方说明余额差额与投资收益的区别，并保留统计范围变化标记的说明。 | [简中](screenshots/copy-gio-zh-900-dark-complete.jpg) · [英文](screenshots/copy-gio-en-900-dark-complete.jpg) |
| 1280×800 浅色完整样本 | 在原生首屏看到数值和卡片下方说明。单日查看时没有比较文案。 | [简中宽窗](screenshots/copy-gio-zh-1280-light-complete.jpg) |
| 证据与回焦 | 两个语言的深色窄窗从缺汇率提示直达 SG Brokerage 的 A · 2026-10-31。Escape 返回各自「查看账户依据 / View account evidence」按钮。 | [简中证据](screenshots/copy-gio-zh-900-dark-evidence.jpg) · [英文证据](screenshots/copy-gio-en-900-dark-evidence.jpg) |

Gio 语义回归覆盖两种语言中缺失变动与真正零值、三项变动都未知、金额完整、单日及跨币种场景。关闭后只读复核五个合成 SQLite 副本。账务事件、余额、行情和汇率均无变化，现有启动配置初始化和日快照维护与前一轮一致。
