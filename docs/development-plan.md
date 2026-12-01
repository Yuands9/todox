# TodoX 开发方案与 Viva 可行性

建议采用 **Go + Viva + SQLite**，先验证 Windows 浮球。Viva 可以作为工作台、快捷面板和设置的统一 UI 框架。**桌面浮球可实现**。Viva `v0.6.10` 已提供逐像素透明、无边框和置顶能力，可先做出基础浮球。贴边吸附、跨屏定位、透明区域点击穿透以及浮球自身免激活的完整行为，要用小原型验证。必要时只为浮球窗口增加 Win32 适配，应用仍可交付为一个 Go 可执行程序。 [Viva 平台支持](https://vivaui.dev/zh/docs/platforms/) · [Viva v0.6.10 Window 配置](https://github.com/vivaui/viva/blob/v0.6.10/app/app.go) · [Viva Windows 置顶实现](https://github.com/vivaui/viva/blob/v0.6.10/internal/platform/windows/always_on_top_windows.go)

## Viva 能力验证

| 需求 | 实现方式 | 核对结果 |
| --- | --- | --- |
| 主窗、设置、快捷面板 | `app.RunApplication`、`ui.OpenWindow`、Viva 表单、列表与自定义绘制 | Windows 后端具备原生窗口、输入和渲染。看板、日历、任务卡片以及视图切换由应用实现。Windows 中文候选框、混合缩放和窄窗滚动需真机验收。 [Viva 窗口指南](https://vivaui.dev/zh/docs/windows/) · [Viva Windows 平台](https://vivaui.dev/zh/docs/platforms/) |
| 托盘、隐藏、恢复 | `AddStatusItem`、`Hide`、`Show` | 可保留隐藏的主窗口维持事件循环。托盘临时面板可用 `WindowPanel`，该窗口失焦关闭。 [Viva 窗口与状态栏](https://vivaui.dev/zh/docs/windows/) |
| 圆形、无边框、置顶 | `WindowFrameless`、`Config.Transparent`、`Window.SetAlwaysOnTop` | 固定版本提供逐像素合成配置。用 `CapabilityTransparentWindow` 和 `OnTransparentChange` 检查支持和实际生效。Windows 置顶由 `SetWindowPos` 实现。 [窗口配置源码](https://github.com/vivaui/viva/blob/v0.6.10/app/app.go) · [Windows 置顶源码](https://github.com/vivaui/viva/blob/v0.6.10/internal/platform/windows/always_on_top_windows.go) |
| 拖动、吸附和显示器变化 | 原型核对窗口拖动区域与 `OnFrameChange`，精确重定位及窗口样式由 Win32 适配补齐 | `Config.Origin` 用于打开时定位。公开的 `DragPreview.MoveTo` 面向整窗点击穿透的拖拽预览。普通交互浮球的动态定位、临时免激活和透明角命中需要单独验收。 [窗口指南](https://vivaui.dev/zh/docs/windows/) · [拖拽预览源码](https://github.com/vivaui/viva/blob/v0.6.10/app/drag_preview.go) |
| 剪贴板、文件与密钥 | `ClipboardText`、`ClipboardImagePNG`、文件对话框、Viva 密钥接口 | Windows 图片支持 PNG 与 DIB 转换。文件拖入与实际截图工具的剪贴板格式需验收。密钥接口可使用 Windows 凭据管理器。 [Viva app API](https://pkg.go.dev/github.com/vivaui/viva/app#ClipboardImagePNG) · [Viva 系统集成](https://vivaui.dev/zh/docs/system-integration/) |
| 全局快捷键与提醒 | `RegisterGlobalShortcut`、`ShowNotification`，Go 管理提醒时间与重试 | Windows 有原生快捷键实现。`v0.6.10` 的通知点击由事件循环分发，Windows 使用通知区域气泡。带稍后提醒操作的浮球卡片可用应用内窗口。 [Windows 快捷键源码](https://github.com/vivaui/viva/blob/v0.6.10/app/global_shortcut_windows.go) · [Viva v0.6.10 发布说明](https://github.com/vivaui/viva/releases/tag/v0.6.10) |
| 存储、模型调用和 OCR | `database/sql` + SQLite，Go HTTP 客户端，按需对接 Windows OCR | 任务业务和备份在 Go 层实现。文字与图片整理先按服务商 API 接入，Windows OCR 作为后续的截图文字回退，需验证中文语言组件与实际打包方式。 [Windows OCR API](https://learn.microsoft.com/en-us/uwp/api/windows.media.ocr.ocrengine) |

## 桌面浮球

### 窗口和焦点

- **浮球窗口**负责显示、悬停、拖动、吸附和发送打开面板的指令。建议默认约 48 逻辑像素，贴边后保留可点的区域。收起、展开和自动吸附时保持当前前台应用的键盘焦点。鼠标按下后超过拖动阈值才移动，释放时计算吸附位置，避免拖动结束误打开面板。
- **快捷面板**由 Viva 渲染，点击浮球或使用新建快捷键后允许获得焦点、输入中文和粘贴。以浮球所在显示器的工作区为边界，优先朝屏幕内侧展开。用户正在编辑草稿时保留输入和焦点。进阶的悬停任务预览先验证免激活显示，再接入可点击任务操作。
- **工作台和托盘**提供浮球隐藏后的恢复入口。常驻时保留隐藏的 Viva 主窗，用户从托盘退出才结束进程。普通窗口置顶覆盖场景作为验收基线，独占全屏场景以 Windows 的实际显示与焦点行为为准。

### 原型与 Win32 适配

1. 在 Viva `v0.6.10` 创建透明无边框测试窗，绘制圆形并调用 `SetAlwaysOnTop(true)`。记录透明回调结果，实际点击透明角和圆内，验证下层窗口收到的鼠标事件与当前焦点。用 `Config.Origin` 验证快捷面板在目标屏幕首次打开的位置。
2. 原型如达不到免激活、拖放后移动和贴边命中要求，在同进程创建专用 Win32 浮球窗口。窗口样式采用 `WS_EX_TOOLWINDOW`、`WS_EX_NOACTIVATE`，用 `SetWindowPos` 的 `HWND_TOPMOST` 和 `SWP_NOACTIVATE` 更新位置及层级。用 `WS_EX_LAYERED` 和 `UpdateLayeredWindow` 提交预乘 Alpha 位图，零 Alpha 区域交给下层窗口。轮廓纯色时也可评估 `SetWindowRgn` 的硬边裁剪。如果使用分层窗口，避免对整个浮球设置 `WS_EX_TRANSPARENT`，否则浮球自身也无法点击。 [Win32 扩展窗口样式](https://learn.microsoft.com/en-us/windows/win32/winmsg/extended-window-styles) · [分层窗口与命中测试](https://learn.microsoft.com/en-us/windows/win32/winmsg/window-features#layered-windows) · [UpdateLayeredWindow](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-updatelayeredwindow) · [SetWindowRgn](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowrgn)
3. 用 `MonitorFromPoint` 和 `GetMonitorInfoW` 获取工作区。计算位置时统一用屏幕物理坐标，用当前显示器 DPI 换算大小和吸附阈值，处理 `WM_DPICHANGED`。持久化显示器标识、贴边方向和沿边比例。显示器断开或工作区变化时重新定位到可用显示器，确保浮球可触达。位置和位图按事件更新。 [GetMonitorInfoW](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getmonitorinfow) · [WM_DPICHANGED](https://learn.microsoft.com/en-us/windows/win32/hidpi/wm-dpichanged) · [SetWindowPos](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowpos)
4. Win32 窗口的创建、事件和销毁由持有其消息循环的线程处理。浮球只向应用发出打开、新建等指令，在 Viva 窗口线程处理界面更新。独立窗口由适配层持有句柄，避免依赖 Viva 的私有结构。

## 应用结构与存储

```mermaid
flowchart LR
    Ball[桌面浮球] --> UI[快捷面板与工作台]
    Tray[系统托盘与快捷键] --> UI
    UI --> Todo[Go 任务与提醒逻辑]
    Todo --> DB[(SQLite)]
    UI --> AI[可选 AI 整理]
    AI --> Draft[待确认草稿]
    Draft --> UI
```

- 一个应用进程、一个任务写入入口。界面发出新增、更新、完成等业务操作，事务提交后通知各窗口刷新。后台模型请求和备份在后台执行，结果回到界面线程。
- SQLite 记录 `tasks`、`task_stages`、`task_steps`、`attachments`、`reminders` 和 `settings`。任务使用稳定 ID，交付日期存本地日历日期，提醒与完成时刻存明确时区对应的时间戳。状态与自定义阶段分别保存，阶段改名、排序时任务引用仍有效。
- 任务与附件在同一事务提交。受大小限制的本地附件存为 BLOB，备份包含一致的 SQLite 快照及版本清单。恢复先在临时文件验证格式、完整性和版本，再备份当前数据，并在单个事务内替换任务与设置。完成重复任务时在同一事务写入完成状态和下一次任务，并用系列与发生日期约束防止重复生成。
- 应用数据使用 TodoX 自有目录、应用标识和凭据名。PomeTodo 迁移入口按正式导出格式读取一次性副本，先预览映射结果。参考仓库标识为 GPL-3.0-only，Viva 标识为 Apache-2.0。方案采用独立实现，公开仓库用于理解行为、数据格式与边界。 [PomeTodo 许可说明](https://github.com/ShiliuX-Team/pometodo#许可与参与) · [Viva 许可证](https://github.com/vivaui/viva/blob/v0.6.10/LICENSE)

## 开发顺序与验收标准

| 阶段 | 实施 | 通过条件 |
| --- | --- | --- |
| 0 · Windows 原型 | 固定 Viva `v0.6.10`，使用 Go 1.26 或更新版本。构建一个主窗、透明浮球、快捷面板和托盘，验证中文输入、截图粘贴与快捷键。 | 普通应用保持前台时浮球可见。圆内可点击，透明角透过。拖动与单击互不干扰。面板能使用中文输入法。不同 DPI 双屏、拔除副屏、Esc 收起和托盘恢复均通过。Viva 负责主要界面，原型决定浮球窗口是否需要 Win32。 |
| 1 · 本地待办闭环 | 实现任务表单、附件、状态、搜索、快捷面板、基础工作台、备份与恢复。 | 用虚构任务覆盖录入、编辑、完成、重启、导出和恢复。损坏备份被拒绝，现有数据可用。两个界面看到同一保存结果。 |
| 2 · 对齐日常功能 | 增加完整看板、日历与记录、自定义阶段、步骤、重复、提醒、番茄钟和 AI 草稿，再补浮球预览与自动备份。 | 验证重复点击、睡眠恢复后提醒与倒计时、午夜日期切换、拖动排期撤销、模型超时和错误响应。AI 失败后原始内容可照常保存。 |
| 3 · 本机交付 | 先交付 Windows x64 ZIP，再按需构建 NSIS 安装包。使用独立程序名和数据目录验证安装、更新与退出。 | 解压启动、退出、重启后浮球和任务恢复。以新的测试目录验证备份还原和数据迁移。 [Viva 构建与打包](https://vivaui.dev/zh/docs/build-and-package/) |

## 本机实现与验证

Windows x64 交付包使用 Go 1.26 或更新版本、Viva `v0.6.10` 和 SQLite。工作台、快捷面板与悬停预览由 Viva 渲染，常驻浮球使用 Win32 分层窗口。窗口自身的鼠标命中与焦点交给 Windows，切换面板由 Viva 应用线程处理。

| 模块 | 主要入口 |
| --- | --- |
| 外形选择、预览及动效 | [设置与预览](../cmd/todox/ball_preview_settings_windows.go) · [浮球渲染](../internal/desktop/ball_art_windows.go) · [外形与材质](../internal/desktop/ball_companion_windows.go) |
| 鼠标命中和吸附 | [Win32 浮球](../internal/desktop/ball_windows.go) · [浮球停靠](../internal/desktop/ball_dock_windows.go) |
| 时段选择与提醒调度 | [时间控件](../cmd/todox/value_picker_windows.go) · [提醒计算](../cmd/todox/timers_windows.go) |
| 数据隔离与 EditorX | [构建渠道](../cmd/todox/build_channel_windows.go) · [工作台唤起](../cmd/todox/workbench_activation_windows.go) |

- 浮球渲染与命中共用外形轮廓。桌宠底图在首次使用对应款式时生成一次，悬停帧复用底图。收起更多外形时，设置页按需生成已显示款式的缩略图。
- 正式版与预览版由同一份源码构建。预览版用 `scripts/build.ps1 -Preview`，默认数据库在 `%LOCALAPPDATA%\TodoX-Preview`。正式版默认数据库在 `%LOCALAPPDATA%\TodoX`，默认实例提供 EditorX 工作台唤起事件。

- Windows 桌面测试验证了圆内命中、透明角穿透、不抢前台焦点及点击指令分发。界面实测覆盖中文标题录入、两个界面共享任务、快捷面板完成任务、拼音首字母搜索、文本选区进入草稿以及拖动任务排期和撤销。解压 ZIP 重启后可载入已保存任务。
- 本地数据测试覆盖阶段改名与排序、重复完成幂等、步骤与附件继承、备份恢复和损坏备份拒绝。模型使用本机模拟接口验证成功响应与服务失败，Windows OCR 使用合成图片独立验证。
- 实机只有一块显示器。混合 DPI 双屏、拔屏恢复、中文输入法候选框和具体截图工具配合仍需对应环境验收。旧任务迁移需 PomeTodo 0.2.17 的导出样本。

测试命令、手动覆盖范围与发布复核见 [测试用例与验收清单](testing.md)。
