<div align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="internal/desktop/assets/tx-light.png">
    <img src="internal/desktop/assets/tx-dark.png" width="64" height="64" alt="TodoX 图标">
  </picture>
  <h1>TodoX</h1>
  <p><strong>从桌面浮球记下待办，在工作台安排今天。</strong></p>
  <p>Windows x64 · 便携运行 · 本地数据</p>
  <p>
    <a href="https://github.com/Yuands9/todox/releases/latest/download/TodoX.exe"><strong>下载 TodoX.exe</strong></a>
    · <a href="https://github.com/Yuands9/todox/releases/latest/download/TodoX-Preview.exe">下载独立预览版</a>
    · <a href="https://cnb.cool/yuands9/todox/-/releases">CNB 镜像</a>
    · <a href="https://github.com/Yuands9/todox/releases">版本日志</a>
  </p>
  <p>双击 EXE 即可运行。已有 TodoX 可在「设置 → 更新」下载新版并重启。</p>
</div>

![TodoX 深色工作台的今日待办，按加急、逾期和今日交付分组](docs/images/workbench.png)

## 记下来，安排好，随手完成

| 桌面浮球 | 离线快记 |
| :--- | :--- |
| 悬停查看待办，点一下就能开始或完成。浮球可以贴边收起，材质、眼睛和透明度可单独调节。 | 输入「明天 上午9点 提醒我发送周报」，TodoX 会在保存前预览交付日期和提醒。也可以保留原文。 |
| <img src="docs/images/floating-preview.png" width="390" alt="月白浮球展开四条待办预览，显示逾期、交付日期和任务状态"> | <img src="docs/images/quick-entry.png" width="390" alt="浅色快捷面板识别任务内容中的交付日期和提醒时间"> |

- **安排任务**　用列表、看板、日历和完成记录管理待办。支持加急、阶段、步骤、搁置、归档和每天或每周重复。
- **推进长期工作**　可在「工作台 → 项目」用个人开发、项目交付或自由安排模板建项目。阶段可以单独记录预计日期、正式截止、等待对象和跟进记录。安排跟进后，到点可从今日列表和浮球处理。普通任务可直接保存，也可选填项目归属。
- **随手收集**　支持拖入文件、粘贴截图和按原始像素查看图片。配置 AI 后，可以把截图或文字整理成可编辑的任务草稿。
- **找到要做的事**　按标题、备注和来源搜索，也可用标题或来源的拼音及首字母查找。
- **安排提醒和专注**　任务支持交付日期、到点提醒和稍后提醒。需要集中处理时，可从面板或浮球开始专注计时。

## 开始使用

1. 下载 `TodoX.exe` 并双击打开。ZIP 版包含 EXE、README 和第三方许可说明。
2. 按 `Ctrl+Alt+T` 新建任务，或悬停浮球查看待办。点关闭会收起窗口，可从浮球或系统托盘重新打开。
3. 在「设置 → 浮球」调整外观和动画，在「设置 → 通用」选择按交付时间或添加时间排序。

| 默认快捷键 | 操作 |
| :--- | :--- |
| `Ctrl+Alt+T` | 打开新建任务 |
| `Ctrl+Alt+Y` | 从支持选区读取的应用中收集选中文字 |
| `Ctrl+V` | 粘贴文字或将截图添加到当前草稿 |
| `Esc` | 关闭当前弹层，或收起任务列表窗口 |

全局快捷键可以在设置中修改。到点提醒和专注提醒需要 TodoX 保持运行。

## 本地数据与 AI

任务、附件和设置保存在 `%LOCALAPPDATA%\TodoX`。「设置 → 存储管理」可导出或恢复 ZIP、设置自动备份，并回收删除内容留下的空间。恢复前会自动备份当前数据。

手动记录、搜索和离线快记均可脱网使用。使用在线 AI 模型时，选中的文字或图片会提交给你配置的模型服务。API 密钥保存在 Windows 凭据管理器中。

## 从源码构建

TodoX 使用 Go、Viva 和 SQLite。在 Windows x64 上安装 Go 1.26 或更新版本后，从仓库根目录运行：

```powershell
go test ./...
powershell -File scripts/build.ps1
```

构建产物为 `dist/TodoX.exe` 和 `dist/TodoX-windows-x64.zip`。默认数据目录的 `TodoX.exe` 启动后会注册用户级 `TODOX_HOME`，供 EditorX 发现。开发或验证时，可用 `TodoX.exe -data-dir <目录>` 使用独立数据目录，或设置 `TODOX_REGISTER_COMMAND=0` 关闭命令注册。

运行 `powershell -File scripts/build.ps1 -Preview` 可生成 `dist/preview/TodoX-Preview.exe`。双击即可与正式版同时运行，预览版的数据和设置位于 `%LOCALAPPDATA%\TodoX-Preview`。浮球和全局快捷键默认关闭，可在预览版的设置中开启。

[产品设计](docs/product-design.md) · [开发方案](docs/development-plan.md) · [测试用例](docs/testing.md) · [问题反馈](https://github.com/Yuands9/todox/issues)
