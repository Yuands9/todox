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
| P01 | 双开正式版、预览版，各创建一条不同标题的任务。退出预览版后打开它。 | 两个窗口同时运行，任务和设置彼此隔离，重开后恢复对应版本的数据。 |
| P02 | 将正式版收起到托盘，再从 EditorX 打开它。 | 正式版工作台恢复，同一数据目录没有新增进程。 |

混合 DPI 多屏、拔除副屏、中文输入法候选框及实际截图工具需按可用硬件和软件验收。

## 发布复核

1. 对同一份源码运行全量测试，再构建正式版与 `-Preview` 预览版。
2. 确认 ZIP 内的 `TodoX.exe` 与单独 EXE 的 SHA-256 相同。把正式 EXE、ZIP 和独立预览 EXE 的校验值写入发布说明。
3. 两个平台的 `main` 与发行标签应能追溯到发布提交。公开发行后检查附件名、大小和 SHA-256。
4. 文档和测试可在发布后向 `main` 提交。已发布的标签用于定位对应二进制源码。
