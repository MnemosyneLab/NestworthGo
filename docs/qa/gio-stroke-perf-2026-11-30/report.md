# Gio 圆角边框性能验收 · 2026-11-30

Apple M2 Mac mini，macOS 27.2（26B123），Go 1.27.4，Gio 0.10.3。基线 `eca68d3ac9bb1b735d6e91e2f94aa6017332c768` 包含 #312，候选源码 `491e6879960fbc50d7d5d52d74f1743dc613c637`。后续验收提交仅追加本报告、测量表和原图。

## 描边归因

Gio 在 UI 布局中记录路径和宽度，渲染线程读取路径时才调用 `collectOps → buildVerts → StrokePathCommands`。常规 allocation profile 的渲染调用栈没有原来的布局调用者。为归因单独运行诊断基线，只给共享边框的已记录路径加标记，让渲染线程以单独一帧调用相同的细分算法。路径坐标、原缓存键和细分参数保持一致。正式 A/B 使用无归因标记的渲染器。

2× Metal 离屏混合场景每轮在新进程预热 14 帧，测量 120 帧。900×600 dp 内有 42 个控件、3 个移动焦点环、42 个 Lucide 图标和一张两条 125 点序列的折线图。基线差分 `alloc_space` 为 761.79 MiB，其中通用描边 671.65 MiB。共享 `ui.StrokeRoundRect` 贡献 338.75 MiB，占描边分配 50.44%，占总分配 44.47%。主要分配点为 `StrokeQuads.append`（307.56 MiB）和 `(*StrokeQuads).addLine`（161.56 MiB）。交接提及的原始约 1 GiB profile 未找到，以上是本轮复现实验。

| 离屏顺序 | Go 分配 B/帧 | 采样 alloc_space | 通用描边 alloc_space | 布局与提交 ms/帧 |
| --- | ---: | ---: | ---: | ---: |
| A1 基线 | 6,609,852 | 753.58 MiB | 663.91 MiB | 6.451 |
| B1 候选 | 3,699,782 | 419.94 MiB | 331.29 MiB | 4.075 |
| B2 候选 | 3,699,824 | 421.59 MiB | 332.09 MiB | 5.537 |
| A2 基线 | 6,609,807 | 756.89 MiB | 664.47 MiB | 6.822 |

两对离屏测量的 Go 分配 B/帧均下降 44.0%。只绘制 96 个动态边框的离屏小基准，两次各测 60 帧，旧描边约 8,471,755 B/帧，双轮廓填充为 4,829 B/帧。该小基准单独衡量边框，混合场景中的其他通用描边仍然存在。

## Mac 原生滚动

两套 `Nestworth Gio.app` 均使用固定 `com.nestworth.gio` 身份和同一个 QA 安装路径。构建、签名验证与启动分别执行。每次启动核对源码 SHA、签名、包名、数据库和设置绝对路径与合成标记。两包使用相同的测量 overlay 记录呈现路径时间和 Go 分配。应用正常运行期间沿用原 GC 和 Metal 设置。探针在测量前后取 profile，采样器每 100 ms 独立从 macOS 读取物理 footprint、进程峰值和 RSS。

四轮按 A1、B1、A2、B2 顺序启动新进程，使用同一 #294 合成种子的四个字节一致副本。账本包含 2 个账户、66 条账务活动，日期为 2026-11-25 至 26。计时使用简体中文、浅色、900×600 dp、1800×1200 物理像素。打开「账务记录」的「全部历史」，保持首批加载 50 条。预热并返回到首条 US$25 合成转账，之后在窗口内逻辑坐标 `[600, 520]` 做六组各五次向下、五次向上的一页手势。记录期内不调整窗口、筛选或主题。退出后四份数据库的完整性、外键、schema 和全部 77 张表均与种子一致。

| 原生轮次 | 滚动测量帧数 | 滚动累计 Go B/帧 | 滚动渲染路径 ms/帧 | 滚动渲染路径合计 | 全段采样 alloc_space | 全段通用描边 alloc_space |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| A1 基线 | 84 | 3,496,205 | 7.42 | 623.50 ms | 325.93 MiB | 301.27 MiB |
| B1 候选 | 83 | 2,686,353 | 6.29 | 522.10 ms | 256.05 MiB | 230.41 MiB |
| A2 基线 | 90 | 3,491,706 | 6.91 | 621.82 ms | 337.46 MiB | 316.84 MiB |
| B2 候选 | 83 | 2,678,841 | 6.18 | 513.16 ms | 266.64 MiB | 241.40 MiB |

两对原生滚动阶段每帧累计分配分别下降 23.16% 和 23.28%。滚动帧耗时为从 `app.FrameEvent` 到布局、渲染提交、无障碍发布和窗口装饰处理结束的墙钟时间。标记间隔含自动化传输和操作等待，约 12–14 秒。工具内直接计时在 B1、A2、B2 分别为 3.63、4.06、3.68 秒，A1 未记录同口径起止时间。以上没有测量手指输入到显示器呈现的时延。

| 原生轮次 | 无输入末两秒 footprint 中位数 | 测量全段采样峰值 | 进程累计峰值，含启动 |
| --- | ---: | ---: | ---: |
| A1 基线 | 631.13 MiB | 631.14 MiB | 632.81 MiB |
| B1 候选 | 617.03 MiB | 619.52 MiB | 619.78 MiB |
| A2 基线 | 631.69 MiB | 631.70 MiB | 633.77 MiB |
| B2 候选 | 617.52 MiB | 620.24 MiB | 620.36 MiB |

无输入末两秒每轮仍有 2 帧周期性刷新，footprint 峰谷差在基线为 0.03 MiB，在候选为 5.19 和 5.36 MiB。四轮在该时段各采集至少 12 个物理 footprint 样本。进程 footprint 是独立的内核观测值。累计 Go 分配量按测量窗口计数。这组方向性结果来自同一台机器和一套滚动场景。其他账本、所有页面、p95 和 Metal 高水位均未评估。[测量摘要](native-metrics.json)

## 视觉与交互

深色和浅色原生对照均用 Tab 到同一「所有类型」筛选器，核对真实焦点与圆角边框。每轮完成等量滚动并返回同一首条转账。像素于离屏 Metal 比较 44 个用例，覆盖 1×/2×、奇偶物理像素、1 dp 和小数 dp 细线、半透明、焦点间隙、胶囊形和最小内孔。直边保持单次混色，内孔、焦点间隙与外部保持底色。角部的最大单通道差为 33/255。大于 8/255 的差异限于理论边缘一物理像素内。方形中心线的旧圆连接及内孔坍缩保留原描边路径，像素一致。原生窗口只实测了 2×。

| 原图 | 基线 | 候选 |
| --- | --- | --- |
| 原生浅色焦点 | [A1](screenshots/native-a-light-focus.jpg) | [B1](screenshots/native-b-light-focus.jpg) |
| 原生深色焦点 | [A1](screenshots/native-a-dark-focus.jpg) | [B1](screenshots/native-b-dark-focus.jpg) |
| 原生滚动 / 返回 | [A1 滚动](screenshots/native-a-scroll.jpg) · [A1 返回](screenshots/native-a-return.jpg) | [B1 滚动](screenshots/native-b-scroll.jpg) · [B1 返回](screenshots/native-b-return.jpg) |
| Metal 浅色 1× | [旧描边](screenshots/stroke-round-rect-light-1x-before.png) | [新轮廓](screenshots/stroke-round-rect-light-1x-after.png) |
| Metal 浅色 2× | [旧描边](screenshots/stroke-round-rect-light-2x-before.png) | [新轮廓](screenshots/stroke-round-rect-light-2x-after.png) |
| Metal 深色 1× | [旧描边](screenshots/stroke-round-rect-dark-1x-before.png) | [新轮廓](screenshots/stroke-round-rect-dark-1x-after.png) |
| Metal 深色 2× | [旧描边](screenshots/stroke-round-rect-dark-2x-before.png) | [新轮廓](screenshots/stroke-round-rect-dark-2x-after.png) |

## 复现及检查

Mac 的共享 UI、图表、Lucide 套件中，仅既有 `TestMacThemeMixedScriptFontFallback` 失败。基线复现相同的 PingFang 字重及 Hiragino 字形失败。跳过该项后套件通过，桌面定向的导航、尺寸、标题栏及焦点测试也通过。常规单测采用原有设置，离屏测量只在显式执行时运行。

```sh
shots="$(mktemp -d)"
NESTWORTH_GIO_SNAPSHOT_DIR="$shots" go -C experiments/gio test -mod=readonly -count=1 \
  -run '^TestStrokeRoundRectMetalPixels$' ./internal/ui
go -C experiments/gio test -mod=readonly -run '^$' \
  -bench '^BenchmarkStrokeRoundRectHeadless$' -benchtime=60x -count=2 -benchmem ./internal/ui
```

原生差分 profile、每帧和 footprint 原始记录及探针源码留在本机验收目录。仓库携带汇总与无私人内容的原图，不含账本、设置、私密路径和任何凭证。
