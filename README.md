<div align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="internal/desktop/assets/tx-light.png">
    <img src="internal/desktop/assets/tx-dark.png" width="64" height="64" alt="TodoX 图标">
  </picture>
  <h1>TodoX</h1>
  <p><strong>从桌面浮球记下待办，在工作台安排任务和推进项目。</strong></p>
  <p>Windows x64 / ARM64 · macOS 13 及以上 · 本地 SQLite 存储</p>
  <p>简体中文 · <a href="README.en.md">English</a></p>
</div>

[下载与安装](#下载与安装) · [快速上手](#快速上手) · [任务与项目](#任务与项目) · [备份与同步](#本地数据备份与同步) · [从源码构建](#从源码构建)

## 下载与安装

| 平台 | 正式版 |
| --- | --- |
| Windows 10/11 · Intel 或 AMD（x64） | [TodoX.exe][win] · [TodoX-windows-x64.zip][win-zip] |
| Windows 11 · ARM64 | [TodoX-arm64.exe][win-arm] · [TodoX-windows-arm64.zip][win-arm-zip] |
| Mac · Apple 芯片（M 系列） | [TodoX-macos-arm64.zip][mac-arm] |
| Mac · Intel 处理器 | [TodoX-macos-amd64.zip][mac-intel] |

表中链接随最新正式版更新。也可以从 CNB 下载同名文件。[CNB 镜像](https://cnb.cool/yuands9/todox/-/releases) · [GitHub 版本记录](https://github.com/Yuands9/todox/releases)

- **Windows**　在「设置 → 系统 → 关于」查看系统类型，双击对应的 EXE 即可运行。下载 ZIP 时，先解压再打开 EXE。
- **Mac**　在苹果菜单的「关于本机」查看芯片。解压对应的 ZIP，将 `TodoX.app` 拖入「应用程序」后打开。正式包使用 ad-hoc 签名。若 macOS 提示无法验证开发者，请核对下载来源，再在「系统设置 → 隐私与安全性」中选择「仍要打开」。

Windows 与 Mac 共用工作台、快捷面板和设置界面。打开「设置 → 更新」可以查看版本记录、检查更新，并选择 GitHub 或 CNB 作为优先下载源。首选来源不可用时会尝试另一来源。

## 快速上手

1. **先记下来。** 点击「新建任务」或按下「快速新增」快捷键。只填标题即可保存，稍后到工作台的「收件箱」整理。
2. **需要时再排期。** 在标题中输入「明天 上午9点 提醒我发送周报」，可直接看到识别出的日期和提醒。选择「应用排期」或「保留原文」，确认后点击「保存任务」。
3. **回到今天。** 在列表查看「今日」，也可以悬停桌面浮球快速查看待办。关闭工作台后，可从浮球、Windows 系统托盘或 Mac 菜单栏重新打开。

| 操作 | Windows | Mac |
| --- | --- | --- |
| 快速新增 | `Ctrl+Alt+T` | `Control+Option+T` |
| 整理选中文字 | `Ctrl+Alt+Y` | `Control+Option+Y` |
| 在任务编辑器中粘贴文字或截图 | `Ctrl+V` | `Command+V` |

可以在「设置 → 快捷键」修改或恢复默认组合键。Mac 要从其他应用收集选中文字，需在「隐私与安全性 → 辅助功能」允许 TodoX 访问选区。

## 任务与项目

![TodoX 今日列表，侧栏显示收件箱、彩色分类和回收站，任务按加急、逾期、今日交付和今日时段分组](docs/images/workbench.png)

- **今日与收件箱**　只填标题的待办会先进入收件箱。今天交付、已经逾期或排在今天的待办，可从「今日」集中查看。任务菜单里的「加入今天」用于把已有任务放进当天计划。
- **列表与看板**　列表适合快速搜索与筛选，看板按任务阶段分栏，「记录」按完成日期查看已完成任务。任务可以拆成步骤或子任务。卡片会显示分类、交付日期、步骤进度和附件数量。
- **筛选与批量整理**　在列表用侧栏选状态或分类，再打开「更多筛选」按项目和交付日期缩小范围。点击「保存为常用筛选…」可把条件加到侧栏。也可以用「批量操作」改交付日期、换分类或归档。删除后可从侧栏底部的回收站恢复。
- **分类与阶段**　「设置 → 分类」可给分类换颜色、排序和控制侧栏显示。隐藏后，任务仍显示原来的分类与颜色。「设置 → 阶段」可调整进行中的阶段，供任务状态和看板使用。

### 安排日期和时段

| 操作 | 适合的场景 |
| --- | --- |
| 交付日期 | 为任务设定截止日，例如周五前交稿。 |
| 加入今天 | 今天先做一部分，仍保留原有交付日期。 |
| 安排时段 | 在日历上预留处理时间，例如今天 14:30 开始写，做 45 分钟。 |
| 提醒时间 | 到指定时刻收到提示。一个任务可以添加多条提醒。 |

在工作台编辑任务时，打开「排期」设置交付日期、时段、提醒及重复规则。快捷面板提供「日期与提醒」和「安排时段…」入口。重复支持每天、每周、工作日、指定星期、每月和每隔几天。

日历提供月视图和周视图。可把右侧任务拖到日期上调整交付日期，也可以先选任务再点击日期。下方的「外部日历」可只读显示 `.ics` 文件或日历订阅。

<details>
<summary>查看日历示例</summary>

![TodoX 月视图，右侧可调整交付日期，下方显示当天任务及安排时段](docs/images/calendar.jpg)

</details>

### 推进项目

打开工作台的「项目 → 新建项目」，按个人开发、项目交付或自由安排模板建立阶段。可以填写预计起止日期、截止日期和等待对象，并在项目下添加待办。用「安排跟进」设定下次检查的时间。到期的跟进可在今日列表和浮球里查看，过程备注保存在「跟进记录」。

![TodoX 项目详情，显示当前阶段、等待对象、截止日期和安排跟进按钮](docs/images/project.jpg)

## 桌面浮球、附件与 AI

- **桌面浮球**　可贴边收起，支持调整外形、眼睛和透明度。开始任务、完成步骤、完成任务和搁置时，可以用不同动画显示状态变化。
- **提醒与专注**　从工作台右侧开始专注，在「设置 → 提醒」调整专注时长、稍后提醒和免打扰时段。要接收系统提醒，请让 TodoX 保持运行，并在系统中允许通知。可在「设置 → 通用」开启开机自启。
- **附件与查找**　任务支持拖入文件、粘贴截图。附件读写和另存在后台进行，编辑页显示处理状态。搜索可匹配标题、备注和来源，标题和来源也支持拼音和首字母。手动录入、中文快记和本地搜索可离线使用。
- **AI 整理**　在「设置 → AI」配置模型后，可以把选中文字或截图整理成任务草稿，检查后再保存。使用在线模型时，参与整理的文字或图片会发送给配置的服务。

![桌面浮球的四种动作，从左至右为开始项目、完成步骤、完成任务、搁置任务](docs/images/task-actions.gif)

| 悬停浮球查看待办 | 保存前预览快记结果 |
| --- | --- |
| <img src="docs/images/floating-preview.png" width="390" alt="浮球展开任务预览"> | <img src="docs/images/quick-entry.png" width="390" alt="快捷面板识别交付日期与提醒"> |

## 本地数据、备份与同步

| 平台 | 正式版数据目录 | 预览版数据目录 |
| --- | --- | --- |
| Windows | `%LOCALAPPDATA%\TodoX` | `%LOCALAPPDATA%\TodoX-Preview` |
| Mac | `~/Library/Application Support/TodoX` | `~/Library/Application Support/TodoX-Preview` |

任务、项目和附件存放在本机的 SQLite 数据库中。打开「设置 → 存储管理 → 打开数据目录」可以查看实际位置。Mac 如果无法创建默认目录，会使用 `~/.local/share/TodoX` 或 `~/.local/share/TodoX-Preview`。

### 备份与恢复

1. 在原设备打开「设置 → 存储管理」，点击「导出备份」。备份 ZIP 包含任务、项目、步骤、附件和应用设置。
2. 将 ZIP 复制到目标设备，在同一页面点击「选择备份恢复」。确认后恢复会替换目标设备的数据，TodoX 会先备份其现有内容。
3. AI 凭据由 Windows 凭据管理器或 Mac 登录钥匙串保存。迁移后需在新设备重新填写 API 密钥和自定义请求头。使用 CLI 模型时，也需在新设备安装相应命令。

「存储管理」可以配置每天或每周自动备份，查看应用数据、附件和备份占用，并用「整理空间」回收本地任务库的空闲空间。

### 用网盘文件夹跨设备同步

在两台设备的「设置 → 存储管理 → 同步文件夹」中，分别选择由 OneDrive 或其他网盘同步的同一个文件夹。点击「立即同步」后，等网盘传输完成再去另一台设备操作。同步涵盖任务、项目、附件和已保存筛选。本机设置各自保存。

两边离线期间都有修改时，可选择「接收所选版本」或「以本机为准」。如果同步文件占用较多，可以在处理完冲突后选择「整理同步历史…」。整理会保留最近三层完整快照和用于识别冲突的版本关系，更早的快照将无法用于恢复。

## 从源码构建

两个平台均需 Go 1.26 或更新版本。以下命令在仓库根目录运行。

**Windows x64 / ARM64 · PowerShell**

```powershell
go test -count=1 ./...
./scripts/build.ps1
./scripts/build.ps1 -Preview
```

**macOS · Xcode Command Line Tools**

```sh
go test -count=1 ./...
scripts/build-macos.sh
scripts/build-macos.sh --preview
```

正式版输出到 `dist/`，本地测试用预览版输出到 `dist/preview/`，两者可以同时运行并使用各自的数据。Windows 默认构建本机架构，可用 `-Architecture amd64` 或 `-Architecture arm64` 指定。在 Apple 芯片 Mac 上，执行 `GOARCH=amd64 scripts/build-macos.sh` 可生成 Intel 版，输出到 `dist/amd64/`。

开发时可用 `TodoX.exe -data-dir <目录>` 或 `dist/TodoX.app/Contents/MacOS/TodoX -data-dir <目录>` 指定独立数据目录。Windows 正式版使用默认数据目录时会注册用户级 `TODOX_HOME`，供 EditorX 发现。设置 `TODOX_REGISTER_COMMAND=0` 可关闭注册。Mac 上可用 `open -b io.github.yuands9.todox` 唤起已安装的正式版。

[产品设计](docs/product-design.md) · [开发方案](docs/development-plan.md) · [测试用例](docs/testing.md) · [问题反馈](https://github.com/Yuands9/todox/issues)

[win]: https://github.com/Yuands9/todox/releases/latest/download/TodoX.exe
[win-zip]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-windows-x64.zip
[win-arm]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-arm64.exe
[win-arm-zip]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-windows-arm64.zip
[mac-arm]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-macos-arm64.zip
[mac-intel]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-macos-amd64.zip
