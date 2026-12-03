# TodoX 后续开发交接

工作区为 `D:\codexProjects\todox`。根目录是日常编辑目录，Git 发布检出位于 `.dev/todox-release`。在 Git 检出操作时请显式指定目录。两个远端分别叫 `github` 和 `cnb`。发布类操作按用户当轮授权执行。

## 当前基线

- 公开正式版为 **v0.2.24**，发布标签对应提交 `8fe986f`。GitHub 和 CNB 都提供 Windows x64、macOS Apple 芯片和 macOS Intel 的正式版与独立预览版。本地发布包和 SHA-256 清单位于 `dist/release-v0.2.24`。
- Windows 使用 `scripts/build.ps1`，macOS 使用 `scripts/build-macos.sh`，三种架构的自动检查见 `.github/workflows/desktop.yml`。后续 GitHub 和 CNB 按[发布复核](testing.md#发布复核)只上传四个正式版安装包。Preview 和 `SHA256SUMS.txt` 留作本地验证。
- 「设置 → 浮球 → 外形」默认显示经典和月白。更多款式为白帆、冰雾、猫猫、果冻、夹心麻薯和青瓷键。猫猫通体黑色且双耳对称竖立，青瓷键有 ESC 字标。眼睛可单独搭配。
- 「设置 → 提醒」的免打扰支持跨午夜。任务排期分别设置交付日期和提醒，可手输或使用日期选择器。普通任务可设置多条提醒。更新检查和下载在 GitHub 不可用时会尝试 CNB。
- 正式版与预览版分别使用 `%LOCALAPPDATA%\TodoX` 和 `%LOCALAPPDATA%\TodoX-Preview`。验证正式版与预览版的交互时优先使用临时数据目录。
- 当前工作区以已有功能为基线。浮球样式的探索先看设计稿，用户明确选定款式后再接入应用。后续开发以新会话中的具体需求为准。

## 开始前看这些文件

- [产品设计](product-design.md)记录当前交互和版本行为。
- [开发方案](development-plan.md)列出关键模块、构建方式和存储约定。
- [测试用例](testing.md)列出自动化、真机用例和发布核对步骤。

常规验证用 `go test -count=1 ./...`。需要真机测试时，先确认桌面可以交给测试使用，再按测试文档启用相关环境变量。
