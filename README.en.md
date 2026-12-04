<div align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="internal/desktop/assets/tx-light.png">
    <img src="internal/desktop/assets/tx-dark.png" width="64" height="64" alt="TodoX icon">
  </picture>
  <h1>TodoX</h1>
  <p><strong>Capture a task from the floating desktop ball and plan your day in the workspace.</strong></p>
  <p>Windows x64 / ARM64 · macOS 13 and later · Local SQLite storage</p>
  <p><a href="README.md">简体中文</a> · English</p>
</div>

## Download and install

| Platform | Stable |
| --- | --- |
| Windows 10/11 · Intel or AMD (x64) | [TodoX.exe][win] · [TodoX-windows-x64.zip][win-zip] |
| Windows 11 · ARM64 | [TodoX-arm64.exe][win-arm] · [TodoX-windows-arm64.zip][win-arm-zip] |
| Mac with Apple silicon (M series) | [TodoX-macos-arm64.zip][mac-arm] |
| Mac with an Intel processor | [TodoX-macos-amd64.zip][mac-intel] |

The links above follow the latest GitHub release. The CNB mirror uses the same filenames. The app interface is in Simplified Chinese. This guide includes the Chinese menu labels where they help you find a setting. [CNB mirror](https://cnb.cool/yuands9/todox/-/releases) · [GitHub release history](https://github.com/Yuands9/todox/releases)

- **Windows.** Double-click the matching `TodoX.exe` or `TodoX-arm64.exe` to run it. If you downloaded the ZIP, extract it first. Check System type under Settings → System → About if you are unsure which Windows download to choose. To check for updates, open 设置 → 更新 (Settings → Updates).
- **Mac.** Check your chip under Apple menu → About This Mac. Extract the matching ZIP, drag `TodoX.app` into Applications, then open it. The release uses an ad-hoc signature and has not been notarized by Apple. If macOS reports that it cannot verify the developer, confirm that you downloaded the app from this project's release page before choosing Open Anyway in System Settings → Privacy & Security. The updater in 设置 → 更新 (Settings → Updates) checks the download size, SHA-256 digest, bundle identifier and code signature.

Windows and Mac share the workspace, quick panel and settings interface. In v0.2.29, board scrolling and calendar navigation are faster with many tasks, and repainting the list allocates less temporary memory.

## Capture your first task

Press the new-task shortcut and type a title. To try Chinese quick entry, enter `明天 上午9点 提醒我发送周报` (“remind me tomorrow at 9 AM to send the weekly report”). Review the date and reminder before saving, or keep the original text. Hover over the floating ball to see your tasks. After closing the workspace, reopen it from the ball, the Windows system tray or the Mac menu bar. Keep TodoX running for reminders and focus timers.

| Action | Windows | Mac |
| --- | --- | --- |
| Create a task | `Ctrl+Alt+T` | `Control+Option+T` |
| Capture selected text from another app | `Ctrl+Alt+Y` | `Control+Option+Y` |
| Paste text or a screenshot into the task editor | `Ctrl+V` | `Command+V` |

Change or reset global shortcuts in 设置 → 快捷键 (Settings → Shortcuts). Configure launch at login in 设置 → 通用 (Settings → General). On a Mac, grant TodoX access under Privacy & Security → Accessibility to capture text from apps that expose their selection. Allow TodoX to send notifications if you want system reminders.

## Tasks and projects

![The task workspace in dark mode, with groups for urgent, overdue and due-today tasks](docs/images/workbench.png)

- **Plan your day.** The list, board, calendar and completion history show the same tasks. Add a task to Today while keeping its delivery date. Set multiple reminders and repeat tasks daily, weekly, on weekdays, on selected days, monthly or every few days. Switch between week and month views or display read-only events from an `.ics` file.
- **Organize your lists.** Combine status, category, project and date filters and save them in the sidebar. Batch selection keeps categories and dates visible. Select multiple tasks to change their category, choose a delivery date or archive them. The trash and its count stay at the bottom of the sidebar, where you can restore tasks individually.
- **Track a project.** Open 项目 (Projects) in the workspace, or right-click the ball and choose 新建项目… (New Project). Start from a personal development, delivery or custom template. Give each phase its own planned dates and deadline, record who you're waiting on, and see follow-ups in the Today list and the ball's task preview.
- **Collect and search.** Drag in files or paste screenshots. Attachment reads, saves and exports run in the background, with progress shown in the editor. Search task titles, notes and sources, or use pinyin and initials for titles and sources. Manual entry, search and Chinese quick entry work offline.
- **Use the floating ball.** Let it tuck against the screen edge and choose its material, eyes and opacity. With animation enabled, it raises a flag when a project or task starts, nods with a check mark for a completed step, smiles with a sparkle for a completed task, and lowers its eyes with a pause symbol when a task is put on hold.

![Floating ball reactions, left to right: start a project, complete a step, complete a task, pause a task](docs/images/task-actions.gif)

| Hover to see tasks | Review a quick entry before saving |
| --- | --- |
| <img src="docs/images/floating-preview.png" width="390" alt="Floating ball with its task preview open"> | <img src="docs/images/quick-entry.png" width="390" alt="Quick panel showing the date and reminder parsed from a task"> |

## Local data, backups and migration

| Platform | Stable data directory | Preview data directory |
| --- | --- | --- |
| Windows | `%LOCALAPPDATA%\TodoX` | `%LOCALAPPDATA%\TodoX-Preview` |
| Mac | `~/Library/Application Support/TodoX` | `~/Library/Application Support/TodoX-Preview` |

On first launch, if macOS prevents creation of the default folder, the stable app uses `~/.local/share/TodoX` and the preview app uses `~/.local/share/TodoX-Preview`. Open the current data folder from Settings.

Use a backup ZIP exported from TodoX to move tasks, projects, steps, attachments and settings between computers, including between Windows and Mac.

1. On the source computer, export a backup ZIP from 设置 → 存储管理 (Settings → Storage).
2. Copy the backup to the destination computer and choose Restore on the same settings page. Restoring replaces the destination's data. TodoX first makes a backup of the existing database.
3. If you use AI, re-enter your API keys and custom request headers on the destination computer. Windows stores these credentials in Credential Manager. Mac uses the login keychain. For a CLI model, install the corresponding command on the new machine and enter its full path in AI settings if needed.

The storage page also lets you schedule backups and reclaim space from deleted items. When you ask an online AI model to organize a task, TodoX sends the selected text or image to the provider you configured. You can edit the resulting draft before saving it.

In 设置 → 存储管理 → 同步文件夹 (Settings → Storage → Sync folder), choose the same OneDrive or other cloud folder on Windows and Mac. Both devices need a version that supports folder sync. After clicking Sync now, wait for the cloud provider to finish uploading or downloading. If both devices were edited offline, TodoX preserves the versions and asks which one to use. Tasks, projects, attachments and saved filters sync. Device settings stay local.

Storage shows local data and sync history separately. After sync finishes, choose 整理同步历史 (Compact sync history) to reclaim space. Confirming keeps the three most recent layers of complete snapshots and the version history used to detect conflicts. Older snapshots can no longer be used for recovery.

## Build from source

Both platforms require Go 1.26 or later. Run these commands from the repository root.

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

Stable builds go to `dist/`. The Windows script defaults to the host architecture. Use `-Architecture amd64` or `-Architecture arm64` to select a build. The local testing build goes to `dist/preview/` and can run alongside the stable app with separate tasks and settings. The Mac build defaults to the host architecture. On an Apple silicon Mac, run `GOARCH=amd64 scripts/build-macos.sh` to build the Intel version in `dist/amd64/`.

For development, pass `-data-dir <directory>` to `TodoX.exe` or `dist/TodoX.app/Contents/MacOS/TodoX` to use a separate database. On Windows, the stable executable registers the per-user `TODOX_HOME` when run with the default data directory so EditorX can find it. Set `TODOX_REGISTER_COMMAND=0` to disable registration. On Mac, use `open -b io.github.yuands9.todox` to open the installed stable app.

[Product design (Chinese)](docs/product-design.md) · [Development notes (Chinese)](docs/development-plan.md) · [Test coverage (Chinese)](docs/testing.md) · [Report an issue](https://github.com/Yuands9/todox/issues)

[win]: https://github.com/Yuands9/todox/releases/latest/download/TodoX.exe
[win-zip]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-windows-x64.zip
[win-arm]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-arm64.exe
[win-arm-zip]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-windows-arm64.zip
[mac-arm]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-macos-arm64.zip
[mac-intel]: https://github.com/Yuands9/todox/releases/latest/download/TodoX-macos-amd64.zip
