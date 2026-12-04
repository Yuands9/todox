# TodoX 测试用例

## Windows 自动化

在 Windows x64 的源码目录运行以下命令。全量测试包括临时 SQLite 数据、测试注册表键和本机模拟 HTTP 服务。

```powershell
go test -count=1 ./...
```

| 场景 | 用例和通过条件 |
| --- | --- |
| 浮球外形 | `TestBallAppearancePicker` 验证默认收起、展开、移除款式回落、每种样式可保存、眼睛独立切换和悬停。 |
| 浮球渲染 | `TestBallPixels`、`TestBallAppearanceArtwork`、`TestBallAppearanceMotionPreview` 覆盖多尺寸、浅色和深色、视线跟随、完成反馈与回到静止状态。 |
| 点击命中 | `TestCompanionClickOutline` 覆盖猫猫两只耳朵和耳间空隙，以及白帆的星点、冰雾的雾边。 |
| 预览列表 | `TestPreviewShowsSeveralTasksAndScrollsForTheRest`、`TestPreviewResizeKeepsTheBallFacingCorner`、`TestPreviewOffersUnfinishedStepsInTheDefaultStage` 验证任务数量、滚动、锚点和下一步入口。 |
| 提醒输入 | `TestReminderValuePickersUseClicksAndWheel` 核对免打扰两个下拉组的间距、选择和保存。任务提醒的滚轮和加减由 `TestTaskReminderScrollsCalendarAndClock` 覆盖。 |
| 多次提醒 | `TestScheduleDateEntryAndReminderList` 覆盖日期输入框、手输、快捷提醒及逐条移除。`TestMultipleRemindersAreDeliveredAndSnoozedIndependently` 覆盖调度、稍后提醒、备份还原及重复任务继承。 |
| 免打扰调度 | `TestQuietEndBoundaries` 核对同日与跨午夜时段、开始和结束时刻、关闭及相同边界。 |
| 持久化和升级 | `internal/todo` 的测试覆盖旧数据库迁移、重复任务和备份恢复。更新下载和替换回退见 `TestReceiveTodoUpdateAndRollback`。 |

## Windows 桌面实测

下面两组用例需要解锁的 Windows 桌面，会占用鼠标。运行时让光标由测试控制。进入普通全量测试时，这两组用例默认跳过。

```powershell
$env:TODOX_DESKTOP_TEST = '1'
go test -count=1 ./internal/desktop -run '^TestNativeBallDesktop$'
Remove-Item Env:TODOX_DESKTOP_TEST

$env:TODOX_PREVIEW_DESKTOP_TEST = '1'
go test -count=1 ./cmd/todox -run '^TestDesktopBallPreview$'
Remove-Item Env:TODOX_PREVIEW_DESKTOP_TEST
```

手工验收选用临时数据目录。需要测试正式版和预览版双开时，可为两者指定不同的 `-data-dir`，也可在隔离用户环境中验证两者的默认目录。

| 编号 | 操作 | 通过条件 |
| --- | --- | --- |
| F01 | 在「设置 → 浮球 → 查看更多」切换白帆、冰雾、猫猫、果冻、夹心麻薯和青瓷键。换眼睛、收起列表，再重启。 | 外形与眼睛分别保存。猫猫双耳竖立且对称，青瓷键显示 ESC。 |
| F02 | 在桌面单击猫猫的左右耳，再点击两耳之间、白帆的星点和冰雾的雾边。 | 双耳命中浮球。轮廓外的区域交给下层窗口。 |
| F03 | 添加 7 条可显示在悬停面板的任务。滚到中段完成或搁置一条，再处理最后一条。 | 最多同时显示 5 条，滚动后可以处理余项。列表尽量保留当前位置，空状态可见，鼠标仍在弹框内时保持展开。 |
| F04 | 把浮球移到屏幕右下角，右击并将鼠标移进菜单，再按 Esc。 | 菜单按可用空间向上展开，鼠标移入菜单时浮球保持展开，Esc 关闭菜单。 |
| R01 | 在工作台和快捷面板设置中输入免打扰开始 23:01、结束 08:00，保存后重新打开。 | 开始、结束各有小时和分钟下拉。下拉组留有间距，窄窗可换行。两组值保存成功。 |
| R02 | 安排一条处于免打扰范围内的待办提醒，观察结束时刻。再尝试保存相同起止时间，最后关闭免打扰。 | 免打扰内暂缓展示待办提醒，结束时重新检查到期提醒。相同起止时间被拦截。关闭后已缓存的免打扰时段清空。 |
| R03 | 在 Windows 和 Mac 上分别点击交付日期、添加提醒、点击已添加的提醒。用日历和手输各设置一条，保存重开并稍后处理其中一条。 | 星期和日期对齐，交付日期与提醒独立。修改或稍后处理一条提醒时，其余提醒继续按原时间触发。 |
| S01 | 从工作台、快捷面板进入设置，用左上角「返回」回到原界面。在「通用」开启开机自启，重新登录后再关闭并复查。 | 返回到原入口。开关状态和系统登录项一致。 |
| P01 | 双开正式版、预览版，各创建一条不同标题的任务。退出预览版后打开它。 | 两个窗口同时运行，任务和设置彼此隔离，重开后恢复对应版本的数据。 |
| P02 | 将正式版收起到托盘，再从 EditorX 打开它。 | 正式版工作台恢复，同一数据目录没有新增进程。 |

混合 DPI 多屏、拔除副屏、中文输入法候选框及实际截图工具需按可用硬件和软件验收。

## 发布复核

1. 对同一份源码运行 Windows x64、Windows ARM64、macOS Apple 芯片和 macOS Intel 的全量测试。`release/v*` 的 CI 构建正式包、上传并重新下载，再从 ZIP 解压并启动，确认能创建数据库。Mac 测试模拟应用支持目录无法创建的情形，并核对备用目录可以写入和再次读取 SQLite 数据。启用 Developer ID 签名时，CI 还验证公证票据和 Gatekeeper 评估。
2. 核对两个 Windows ZIP 内的 EXE 分别与各自单独 EXE 的 SHA-256 一致，并在本地记录所有正式包的大小和 SHA-256。
3. GitHub 和 CNB 使用同一发行标签，上传 `TodoX.exe`、`TodoX-arm64.exe`、`TodoX-windows-x64.zip`、`TodoX-windows-arm64.zip`、`TodoX-macos-arm64.zip` 和 `TodoX-macos-amd64.zip`。Preview 和 `SHA256SUMS.txt` 留在本地。公开发行后从两处重新下载，核对附件的文件名、大小和 SHA-256，再在 GitHub 不可访问时验证 CNB 的版本检查与下载。
4. 文档和测试可在发布后向 `main` 提交。已发布的标签用于定位对应二进制源码。

Mac 默认使用临时签名，可以从 GitHub 或 CNB 分发。确认安装包来自项目发行页后，用户可在「系统设置 → 隐私与安全性」中按 macOS 提示选择「仍要打开」。启用 Developer ID Application 签名和 Apple 公证时，CI 从 GitHub Actions secrets 读取 `APPLE_CERTIFICATE_P12_BASE64`、`APPLE_CERTIFICATE_PASSWORD`、`APPLE_NOTARY_API_KEY_BASE64`、`APPLE_NOTARY_KEY_ID` 和 `APPLE_NOTARY_ISSUER_ID`。Mac 本地可用 `TODOX_MAC_SIGN_IDENTITY` 和 `TODOX_MAC_NOTARY_PROFILE` 指定已配置的签名身份和 `notarytool` 钥匙串配置。

## macOS 验证

在 Mac 上运行 `go test -count=1 ./...`。用例会创建临时数据库，检查中文快记、拼音搜索、加急状态、重复任务、附件按需读取、ZIP 备份恢复和更新失败回滚。本机模拟模型服务覆盖请求、凭据传递与草稿解析。

运行 `scripts/test-macos-ui.sh` 复用 Windows 和 Mac 的 Viva 界面测试，覆盖工作台切换、搜索、分类操作、任务编辑与浮球外观。发布验证还会从下载的 Mac ZIP 启动应用，检查工作台窗口实际出现在桌面上，并确认隔离目录中创建了有效的 SQLite 数据库。

以下为迁移到共用 Viva 界面之前，在 Apple Silicon、macOS 13.5、Go 1.26.11 上使用独立数据目录得到的历史数据。

| 场景 | 观测结果 |
| --- | --- |
| 工作台显示 200 条文字任务，开启浮球，观察 90 秒 | 结束时物理内存约 41 MiB，数据库从启动到退出均为 94,208 字节。 |
| 本轮重新打包的正式版，独立数据库中有 200 条短文字任务，开启工作台和浮球，静置 65 秒 | 第 5、35、65 秒物理内存分别为 21.7、21.8、22.1 MiB。数据库一直为 86,016 字节，正常退出后完整性检查通过，仍有 200 条任务。系统 `leaks` 报告一个 32 字节的 `OS_xpc_date` 对象。 |
| 连续五次从相同数据目录重新启动 | 新进程退出，原进程继续运行；向原应用发送系统退出请求后正常退出。 |
| 连续 40 次通过编辑器新建并保存任务，打开设置并保存，然后关闭工作台 | 第 10、20、30、40 轮物理内存分别约 25、27、30、31 MiB；工作台窗口保持一个。 |
| 保持一条任务，重复编辑、保存和关闭工作台及设置 500 次 | 第 100 轮物理内存约 31 MiB，第 500 轮约 49 MiB；窗口数保持 5 个（含系统窗口）。每次采样均检测到 3 个尚存的窗口控制对象。 |
| 使用系统 `leaks` 检查 200 条任务的进程 | 报告一个 32 字节的 XPC 日期对象；符号定位到 Go 的 `runtime.osinit_hack_trampoline`，五次重复唤起后仍是同一地址、同一大小。 |

物理内存采用 macOS 的 physical footprint 指标。附件、图片解码和本地模型会改变实际峰值。本轮在 Apple Silicon 原生和 Rosetta 运行的 Intel 构建上分别通过界面回归，使用另行挂载的 HFS+ 测试卷验证了跨卷附件导出、ZIP 备份和恢复。Intel 实机、多屏、第三方应用选区、系统通知授权和真实模型服务仍需在相应环境下验证。
