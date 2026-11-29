# Gio 名录原生验收 · 2026-11-29

Mac mini，Apple Silicon，macOS 27.2（26B123），Go 1.27.4。云电脑 PDF 和原图用于定位差异，下表记录独立的 Mac 原生验证。

| 测试包 | 包内源码提交 |
| --- | --- |
| `Nestworth.app`（`com.nestworth.dev`） | `ab51751381e46c9623c0cceb6ccff11303df4f5b`，复用已签名的 Wails 包。与本轮主干相比，`cmd/nestworth`、`internal`、`frontend`、根 Go 模块文件及 `build/darwin` 的 Git diff 为空。 |
| `Nestworth Gio.app`（`com.nestworth.gio`），修复前 | `9703b1baeb5745784c9416a3a68717088788ac03`，本轮起点，含已合并的 #308。 |
| 同一固定 Gio 测试包，修复后 | `92a0ec9785408d3c4769e41ab42412545f65128d`。验收报告和截图在后续提交追加。 |

包内构建信息均为 `vcs.modified=false`。构建、签名验证和原生启动分别执行。每次启动前核对固定包名、签名、源码提交、`NESTWORTH_DATABASE_PATH`、`NESTWORTH_SETTINGS_PATH` 和合成家庭标记 `Analytics QA`。两端使用同一 USD 种子的独立副本，简体中文、浅紫配色、Asia/Singapore、ISO 日期。每类名录预置「甲」「乙」和「归档」三个合成条目。下列尺寸为设定的逻辑尺寸，原图保留 Retina 像素及各端窗框。

## 列表与文案

从侧栏「名录」依次打开「成员」「机构」「分组」。四组窗口中，两端都呈现「名录」标题、用途说明、三类标签、各类添加入口和列表行操作。机构类型显示「银行」「券商」等业务文本。Gio 在搜索框同行呈现「显示已归档」，Wails 将它置于列表区域上方。Gio 保留「按名称筛选」和行内「查看」入口。

| 配置 | Wails 原图 | 主干 Gio 原图 |
| --- | --- | --- |
| 1280×800 浅色 | [成员](screenshots/wails-1280-light-members-list.jpg) · [机构](screenshots/wails-1280-light-institutions-list.jpg) · [分组](screenshots/wails-1280-light-groups-list.jpg) | [成员](screenshots/before-gio-1280-light-members-list.jpg) · [机构](screenshots/before-gio-1280-light-institutions-list.jpg) · [分组](screenshots/before-gio-1280-light-groups-list.jpg) |
| 1280×800 深色 | [成员](screenshots/wails-1280-dark-members-list.jpg) · [机构](screenshots/wails-1280-dark-institutions-list.jpg) · [分组](screenshots/wails-1280-dark-groups-list.jpg) | [成员](screenshots/before-gio-1280-dark-members-list.jpg) · [机构](screenshots/before-gio-1280-dark-institutions-list.jpg) · [分组](screenshots/before-gio-1280-dark-groups-list.jpg) |
| 900×600 浅色 | [成员](screenshots/wails-900-light-members-list.jpg) · [机构](screenshots/wails-900-light-institutions-list.jpg) · [分组](screenshots/wails-900-light-groups-list.jpg) | [成员](screenshots/before-gio-900-light-members-list.jpg) · [机构](screenshots/before-gio-900-light-institutions-list.jpg) · [分组](screenshots/before-gio-900-light-groups-list.jpg) |
| 900×600 深色 | [成员](screenshots/wails-900-dark-members-list.jpg) · [机构](screenshots/wails-900-dark-institutions-list.jpg) · [分组](screenshots/wails-900-dark-groups-list.jpg) | [成员](screenshots/before-gio-900-dark-members-list.jpg) · [机构](screenshots/before-gio-900-dark-institutions-list.jpg) · [分组](screenshots/before-gio-900-dark-groups-list.jpg) |

## 创建、编辑和键盘

| 验收 | 复现与结果 | 原图 |
| --- | --- | --- |
| 新建主操作 | 三类列表分别点「添加」。两端都打开右侧抽屉并将实际焦点置于名称框。主干 Gio 的「添加」只占按钮本身宽度。修复后「添加」位于最后一个字段下方，与其他输入同宽。常规浅色和深色窄窗均实测。 | [Wails 1280 浅色成员](screenshots/wails-1280-light-member-create.jpg) · [修复前 Gio 成员](screenshots/before-gio-1280-light-member-create.jpg) · [修复后 Gio 成员](screenshots/gio-1280-light-member-create.jpg) · [修复后 Gio 机构](screenshots/gio-1280-light-institution-create.jpg) · [修复后 Gio 分组](screenshots/gio-1280-light-group-create.jpg) · [Wails 900 深色分组](screenshots/wails-900-dark-group-create.jpg) · [Gio 成员](screenshots/gio-900-dark-member-create.jpg) · [Gio 机构](screenshots/gio-900-dark-institution-create.jpg) · [Gio 分组](screenshots/gio-900-dark-group-create.jpg) |
| 新建 Tab 与 Escape | 900 深色，名称框按 Tab。成员、分组聚焦图标选择，机构聚焦机构类型，预设为「银行」。按一次 Escape 关闭抽屉并将实际焦点还给同一「添加」入口，两端三类均通过。 | [Wails 机构](screenshots/wails-900-dark-institution-create.jpg) · [Gio 机构](screenshots/gio-900-dark-institution-create.jpg) |
| 行内编辑 Escape | 点「编辑」，在名称框录入待取消文本，按 Tab 直到同一行「归档」实际获得焦点。Wails 分组按一次 Escape 关闭编辑。主干 Gio 分组在归档按钮处按 Escape 后仍保留编辑和草稿。新版 Gio 深色窄窗三类均在一次 Escape 后恢复原名称与「编辑」焦点。 | [Wails 归档焦点](screenshots/wails-1280-dark-group-archive-focus.jpg) · [Gio 修复前按键后](screenshots/before-gio-1280-light-group-escape-from-archive.jpg) · [Gio 修复后归档焦点](screenshots/gio-900-dark-group-archive-focus.jpg) · [Gio 修复后回焦](screenshots/gio-900-dark-group-escape-from-archive.jpg) |
| 行内取消与保存回焦 | 输入临时名称后按「取消」。Wails 机构、Gio 成员均恢复原行和「编辑」焦点。两端编辑时均在原行显示「保存」「取消」。保存后 Wails 成员和分组回到列表容器，Gio 三类都回到更新条目的「编辑」，方便继续操作。 | [Wails 机构取消](screenshots/wails-900-dark-institution-cancel.jpg) · [Gio 成员取消](screenshots/gio-900-dark-member-cancel.jpg) · [Wails 分组编辑](screenshots/wails-1280-light-group-edit.jpg) · [Gio 分组编辑](screenshots/gio-1280-light-group-edit.jpg) · [Gio 分组保存](screenshots/gio-1280-light-group-saved.jpg) |
| 真实保存及重启 | 1280 浅色，在两端分别创建「合成新增成员／机构／分组」，再改为「合成保存成员／机构／分组」。退出应用并重开同一副本，三类列表各读回对应条目。 | [Wails 成员](screenshots/wails-1280-light-member-reopened.jpg) · [Wails 机构](screenshots/wails-1280-light-institution-reopened.jpg) · [Wails 分组](screenshots/wails-1280-light-group-reopened.jpg) · [Gio 成员](screenshots/gio-1280-light-member-reopened.jpg) · [Gio 机构](screenshots/gio-1280-light-institution-reopened.jpg) · [Gio 分组](screenshots/gio-1280-light-group-reopened.jpg) |
| 搜索与详情 | Gio 900 深色，在三类各搜索「合成…乙」，对应「甲」从结果消失。点成员的「查看」，返回后保持「成员」标签和原搜索词。 | [成员搜索](screenshots/gio-900-dark-members-search.jpg) · [机构搜索](screenshots/gio-900-dark-institutions-search.jpg) · [分组搜索](screenshots/gio-900-dark-groups-search.jpg) · [成员详情](screenshots/gio-900-dark-member-detail.jpg) · [原搜索范围](screenshots/gio-900-dark-member-return.jpg) |
| 归档筛选 | 勾选「显示已归档」，三类都出现各自的合成归档行，取消勾选返回活跃列表。Wails 常规浅色和 Gio 深色窄窗均通过。 | [Wails 成员](screenshots/wails-1280-light-members-archive.jpg) · [Wails 机构](screenshots/wails-1280-light-institutions-archive.jpg) · [Wails 分组](screenshots/wails-1280-light-groups-archive.jpg) · [Gio 成员](screenshots/gio-900-dark-members-archive.jpg) · [Gio 机构](screenshots/gio-900-dark-institutions-archive.jpg) · [Gio 分组](screenshots/gio-900-dark-groups-archive.jpg) |

## 数据与自动化检查

退出应用后只读复核了 10 份合成 SQLite 副本，包括两个写入副本及八个仅导航、筛选或取消的副本。两个写入副本各在成员、机构、分组三类中精确记录一次新增和一次修改。其余八份没有名录写入。十份的 schema、外键及 68 张无关表核对通过，另有正常启动配置及派生估值维护。数据库、设置文件和 AX 输出均留在本地验收目录。

以下命令在 Mac 通过 10 个顶层测试，其中名录端到端回归分别运行成员、机构、分组三个子测试。新增断言检查「添加」与表单等宽，以及归档按钮获得焦点时按 Escape 恢复原行、原焦点和数据。现有回归覆盖归档／恢复与依赖保护、创建失败重试、搜索及导航范围。

```sh
go -C experiments/gio test -mod=readonly -p 2 -count=1 -v ./internal/desktop \
  -run 'Test(Directory|NavigationRestoresDirectory|Institutions|RecentRestoresDistinctDirectory|MemberDirectory|GroupDirectory|PagesNameTheirResponsiveThresholds)'
```

本次原生保存使用默认图标和默认银行类型。自选图标保存、原生归档／恢复写入、机构及分组详情跳转、VoiceOver 和性能未复验。宽深、窄浅两组用于主干双端列表对照，修复后的交互复验使用宽浅和窄深。
