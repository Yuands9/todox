<div align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="internal/desktop/assets/tx-light.png">
    <img src="internal/desktop/assets/tx-dark.png" width="64" height="64" alt="TodoX 图标">
  </picture>
  <h1>TodoX</h1>
  <p><strong>从桌面浮球记下待办，在工作台安排今天。</strong></p>
  <p>Windows x64 / ARM64 · macOS 13 及以上 · 本地 SQLite 存储</p>
  <p>简体中文 · <a href="README.en.md">English</a></p>
</div>

## 下载与安装

| 平台 | 正式版 |
| --- | --- |
| Windows 10/11 · Intel 或 AMD（x64） | [TodoX.exe][win] · [TodoX-windows-x64.zip][win-zip] |
| Windows 11 · ARM64 | [TodoX-arm64.exe][win-arm] · [TodoX-windows-arm64.zip][win-arm-zip] |
| Mac · Apple 芯片（M 系列） | [TodoX-macos-arm64.zip][mac-arm] |
| Mac · Intel 处理器 | [TodoX-macos-amd64.zip][mac-intel] |

以上链接指向 GitHub 最新发行版。国内下载也可以在 CNB 选择同名文件。[CNB 镜像](https://cnb.cool/yuands9/todox/-/releases) · [GitHub 版本记录](https://github.com/Yuands9/todox/releases)

- **Windows**　双击对应的 `TodoX.exe` 或 `TodoX-arm64.exe` 即可运行。使用 ZIP 时，先解压，再打开里面的 EXE。可在 Windows 的「设置 → 系统 → 关于」查看系统类型。更新入口在「设置 → 更新」。
- **Mac**　在苹果菜单的「关于本机」查看芯片。解压对应的 ZIP，将 `TodoX.app` 拖入「应用程序」后打开。当前发行包使用本机 ad-hoc 签名，尚未经过 Apple 公证。若系统提示无法验证开发者，确认文件来自本项目发行页后，可在「系统设置 → 隐私与安全性」中允许打开。更新入口在「设置 → 更新」，会校验下载包的大小、SHA-256、应用标识和代码签名。

Windows 和 Mac 使用同一套工作台、快捷面板和设置界面。v0.2.29 加快了大量任务时的看板滚动和日历切换，列表重绘所需的临时内存也更少。

## 记下第一条任务

按下新建任务快捷键，输入「明天 上午9点 提醒我发送周报」。保存前可以核对识别出的交付日期和提醒，也可以保留原文。任务保存后，悬停浮球即可查看待办。关闭工作台后，可从浮球、Windows 系统托盘或 Mac 菜单栏重新打开；到点提醒和专注计时需要 TodoX 保持运行。

| 操作 | Windows | Mac |
| --- | --- | --- |
| 新建任务 | `Ctrl+Alt+T` | `Control+Option+T` |
| 收集其他应用中选中的文字 | `Ctrl+Alt+Y` | `Control+Option+Y` |
| 在任务编辑器中粘贴文字或截图 | `Ctrl+V` | `Command+V` |

在「设置 → 快捷键」可修改或恢复全局快捷键，在「设置 → 通用」可开启开机自启。Mac 首次收集选区时，需在「隐私与安全性 → 辅助功能」中允许 TodoX 读取其他应用的选中文字。要接收系统提醒，请在通知设置中允许 TodoX 发送通知。

## 任务与项目

![TodoX 深色工作台按加急、逾期和今日交付分组显示待办](docs/images/workbench.png)

- **安排任务**　列表、看板、日历和完成记录共享同一组任务。用「加入今天」安排当天要做的事项，同时保留交付日期。在「排期」中可分别设置交付日期和多条提醒，支持每天、每周、工作日、指定星期、每月及每隔几天重复。日历可切换周视图和月视图，也能只读显示 `.ics` 文件中的日程。
- **整理清单**　在列表中组合状态、分类、项目和日期，常用筛选可保存到侧栏。「批量操作」保留任务卡片上的分类和日期，可换分类、通过日期选择器改交付日期或归档。回收站和条目数固定在侧栏底部，可单条恢复任务。
- **推进项目**　在工作台选择「项目」，或右键浮球选择「新建项目…」。从个人开发、项目交付或自由安排模板开始，为各阶段设置预计日期、截止日期和等待对象。跟进到期后，可以从今日列表或浮球继续处理。
- **收集与查找**　可拖入文件、粘贴截图。读取、保存任务附件和另存文件都在后台进行，编辑页会显示进度。搜索支持标题、备注和来源，标题和来源也支持拼音及首字母。手动记录、搜索和中文快记均可离线使用。
- **桌面浮球**　支持贴边收起、自定义材质、眼睛和透明度。开启动画后，新建项目或开始任务会举旗，完成步骤会点头打勾，完成任务会微笑闪星，搁置任务会垂眼暂停。

![桌面浮球的四种动作，从左至右为开始项目、完成步骤、完成任务、搁置任务](docs/images/task-actions.gif)

| 悬停浮球查看待办 | 保存前预览快记结果 |
| --- | --- |
| <img src="docs/images/floating-preview.png" width="390" alt="浮球展开任务预览"> | <img src="docs/images/quick-entry.png" width="390" alt="快捷面板识别交付日期与提醒"> |

## 本地数据、备份与迁移

| 平台 | 正式版数据目录 | 预览版数据目录 |
| --- | --- | --- |
| Windows | `%LOCALAPPDATA%\TodoX` | `%LOCALAPPDATA%\TodoX-Preview` |
| Mac | `~/Library/Application Support/TodoX` | `~/Library/Application Support/TodoX-Preview` |

Mac 首次启动时，如果系统不允许创建尚不存在的默认目录，稳定版会使用 `~/.local/share/TodoX`，预览版会使用 `~/.local/share/TodoX-Preview`。在设置中可以打开实际数据目录。

迁移电脑或切换系统时，可用 TodoX 导出的备份 ZIP 转移任务、项目、步骤、附件和设置。

1. 在原电脑打开「设置 → 存储管理」，导出备份 ZIP。
2. 将备份复制到新电脑，在同一设置页选择恢复。恢复会替换目标端的数据，TodoX 会先备份现有数据。
3. 使用 AI 整理时，在新电脑重新填写 API 密钥和自定义请求头。Windows 将凭据保存在系统凭据管理器，Mac 使用登录钥匙串。使用 CLI 模型时，还需安装相应命令，必要时在 AI 设置中指定其完整路径。

存储设置也支持自动备份和回收已删除内容占用的空间。主动使用在线 AI 整理时，所选文字或截图会发给配置的模型服务，生成的任务草稿可在保存前修改。

在「设置 → 存储管理 → 同步文件夹」，可让 Windows 和 Mac 使用同一个 OneDrive 或其他网盘文件夹。两台设备都需支持文件夹同步。每次点击「立即同步」后，等待网盘上传或下载完成。两边离线都改过时，TodoX 会保留不同的版本并让你选择。同步涵盖任务、项目、附件和已保存筛选，本机设置各自保存。

「存储管理」会分别显示本地数据和同步历史的占用。空间不足时，可在同步完成后选择「整理同步历史」。确认后保留最近三层完整快照和用于识别冲突的版本关系，更早的快照将无法用于恢复。

## 从源码构建

两个平台均需 Go 1.26 或更新版本。以下命令在仓库根目录运行。

**Windows x64 / ARM64 · PowerShell**

```powershell
go test ./...
powershell -File scripts/build.ps1
powershell -File scripts/build.ps1 -Preview
```

**macOS · Xcode Command Line Tools**

```sh
go test -count=1 ./...
scripts/build-macos.sh
scripts/build-macos.sh --preview
```

正式版输出到 `dist/`。Windows 默认使用本机架构，也可用 `-Architecture amd64` 或 `-Architecture arm64` 指定。本地测试用的独立预览版输出到 `dist/preview/`，可与正式版同时运行，任务和设置各自保存。Mac 默认构建本机架构。在 Apple 芯片 Mac 上，`GOARCH=amd64 scripts/build-macos.sh` 可生成 Intel 版并输出到 `dist/amd64/`。

开发时可用 `TodoX.exe -data-dir <目录>` 或 `dist/TodoX.app/Contents/MacOS/TodoX -data-dir <目录>` 指定独立数据目录。Windows 正式版使用默认数据目录时，会注册用户级 `TODOX_HOME` 供 EditorX 发现；设置 `TODOX_REGISTER_COMMAND=0` 可以关闭注册。Mac 上可用 `open -b io.github.yuands9.todox` 唤起已安装的正式版。

[产品设计](docs/product-design.md) · [开发方案](docs/development-plan.md) · [测试用例](docs/testing.md) · [问题反馈](https://github.com/Yuands9/todox/issues)

[win]: https://github.com/Yuands9/todox/releases/latest/download/TodoX.exe
[win-zip]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-windows-x64.zip
[win-arm]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-arm64.exe
[win-arm-zip]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-windows-arm64.zip
[mac-arm]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-macos-arm64.zip
[mac-intel]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-macos-amd64.zip
