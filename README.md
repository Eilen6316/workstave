# Workstave

[English](#english) | [简体中文](#简体中文)

## English

Workstave is an early-stage, local-first persistent work runtime written in Go. The goal is to let several independent conversations share one Work, and to coordinate sessions of different agent harnesses (currently Claude Code, Codex CLI, and Pi CLI) through a single controller.

**Experimental.** The Electron desktop client and CLI share a local Go service. [Start the desktop app](#desktop-quick-start) or explore the runtime below.

- Minimal drivers for Claude Code CLI, Codex CLI, and Pi CLI (`internal/harness/claudecode`, `internal/harness/codex`, `internal/harness/codex/appserver`, `internal/harness/pi`).
- Cross-platform process-tree termination (`internal/procgroup`): process groups on Linux and macOS, Job Object + `taskkill /T /F` on Windows, plus OS process start-identity checks.
- Run outcome classification from terminal events only (`internal/outcome`).
- A SQLite store (`internal/store`, schema v10) for Works, Conversations, Mailbox, versioned WorkFacts, Main Runs, Task Contracts, fine-grained input refs, file/git artifacts, and cursor-ordered Work events.
- Unified Runner & Workflow orchestration (`internal/runner`, `internal/workflow`, `internal/worktree`) supporting shared-Work Main processing, cross-Harness Worker delegation, Join unblocking, reconciliation, and active Worker cancellation.
- Authenticated loopback HTTP/JSON + SSE Daemon API (`internal/daemonapi`) used automatically by CLI commands and the thin Electron desktop client (`desktop/`).

### Desktop quick start

From the repository root, use Go 1.26.11, Node.js 22 and npm. Install Git for isolated branches. Set up at least one assistant CLI (Claude Code, Codex or Pi) and sign in with that CLI. On Windows, change the build output to `bin/workstave.exe`.

```sh
go build -o bin/workstave ./cmd/workstave
cd desktop
npm ci
npm run build
npm start
```

1. Select **W → Setup check**. Check the local service, Git, the local binary or Go fallback, assistant availability and the project folder. Select **Refresh** after configuration. Detection does not verify sign-in, model access or billing.
2. For code changes, open **Project settings** first and choose the repository folder. Otherwise, send your goal directly to create a project and chat. Starter examples only fill the composer.
3. In **Tasks**, enter a goal. The title defaults to the first 48 characters of the first line. Expand **More settings** for a title, acceptance criteria, assistant or model.
4. In chat, open **Team activity** using the top-right menu. Inspect dependencies, the latest output, elapsed time when available, reported usage and Git changes. Approve work, request cancellation or accept a reviewed result. Cancellation remains pending until the actual stop is observed.

### From a goal to a task

- **First launch** · Follow the three steps on the empty workspace, or skip them and use **Show guide** later. In **W → Setup check**, choose a detected default assistant for new projects. If it disappears, Workstave falls back to an available assistant. Manage credentials and sign-in in the CLI.
- **New project** · Describe a goal such as “Build a weather dashboard, include forecasts”. Local rules suggest an editable name. Creating the project puts the original text in a chat draft. Review it before sending.
- **Tasks** · Choose code review, bug fix, tests or documentation to append a goal and acceptance criteria. Edit both before submitting. Assistant suggestions use installed candidates, the project worker list and keyword matches with accepted tasks in this project. Select **Use suggestion** to apply one.

### Returning to work

- **Resume last workspace** restores the last project's available tabs, chat, view and panels after a normal close or reload. Use the banner or command palette. The snapshot is local to the state directory. Missing chats are skipped and tasks are never replayed.
- **Task alerts** appear in the open workspace when an observed task becomes ready for review, accepted, failed or needs checking. Click the banner to open Tasks. Enable background notifications in **W → Setup check** to show only the outcome in system notifications. The app must remain open and the OS must allow notifications.
- **Updates** · In **W → Setup check**, check now or opt into checks on launch and every 24 hours. Automatic checks and system notifications default to off. Source builds, Linux and other unsupported installations check GitHub Releases and offer a link for manual updates. Your checkout stays untouched.
- **Packaged updates** require a signed macOS build or a Squirrel.Windows installation and compatible public release assets. Checks use the [Electron update service](https://update.electronjs.org/) with platform, architecture and app version. A compatible update downloads during the check and installs on restart. Save work before selecting **Restart and install**.

### Desktop navigation and shortcuts

Use the **⌘** button on the left rail or **Ctrl+K** to open the command palette. Type a command name such as `theme` or `setup`. Shortcuts apply while the Workstave window has focus. On macOS use **⌘** in place of **Ctrl**. Other open dialogs and active input method composition take priority.

| Shortcut | Action |
| --- | --- |
| Ctrl+K | Open or close the command palette |
| Ctrl+F | Search current project chats by title or ID, and active projects by ID or folder path |
| Ctrl+N | Create a chat in the current project while connected |
| Ctrl+1 / 2 / 3 / 4 / 5 | Switch to Chats, Tasks, Shared, Members or Project files |
| Ctrl+Shift+F | Search message text across active projects |
| Ctrl + backtick | Toggle the console |
| ↑ / ↓ and Enter | Select and open a search result or run a command |
| Esc in search | Clear the query, then press again to close |

Ctrl+F highlights matching titles. Use Ctrl+Shift+F for message bodies. Both searches exclude archived content. Drafts are stored locally without encryption, separately for each state directory, project and chat. Use × in the composer to discard one.

### Using the desktop workspace

- **Project files** opens the selected project's folder. Expand folders on demand and select a UTF-8 text file up to 256 KiB for read-only preview. The browser skips symbolic links and common private paths such as `.git`, `.ssh` and `.env`. Other files can still contain sensitive content. Use **Refresh** after external changes.
- **Git changes** are available on task cards with a worktree branch. Open the diff, expand a file and switch between **Unified** and **Side by side**. Line numbers and change counts apply to the returned patch. A truncated patch can omit changes.
- **Chat tabs** appear after visiting two chats in one project. Use left and right arrow keys on a tab to switch, or Delete to close it. Closing a tab keeps the chat and draft.
- **Panel sizes** can be adjusted by dragging the list edge, the team drawer edge or the top of the console. Focus the separator and use arrow keys for 16 px steps. Double-click it or press Enter to reset. Preferred sizes are saved locally and constrained by the window.
- **Message search** requires the updated local service. Enter up to 128 characters and submit. Search matches literal substrings, ignores ASCII letter case and returns 40 hits per page, newest first. Selecting a hit opens the chat with its matching excerpt above the conversation, including hits outside the currently loaded history.
- **Favorites and pins** are independent. In the project menu, use ☆ to favorite a project and ↑ to pin it. Pinned projects come first, followed by favorites. **Favorites only** filters the menu. Preferences are local to the state directory.

### Reading long chats

- Scroll up to read without following incoming replies. Use **Jump to latest** to resume. Older messages load on demand when the local service supports paging.
- Assistant replies support Markdown tables, headings, quotes, lists and fenced code. Wide tables and code scroll inside the bubble. Long code previews expand on demand and the copy button uses the full block.
- A skeleton appears while an uncached chat loads. Cached history stays visible during refresh. System reduced-motion settings disable decorative transitions and animations.
- The desktop uses system fonts and a shared scale for text, spacing and focus indicators. Switch light and dark modes from the rail or command palette. In a narrow chat pane the editor sits above the controls, leaving room for multiline drafts.

### Following multi-agent work

Open **Tasks** (Ctrl+2) to track the current project. The progress bar counts accepted tasks out of all listed tasks, including cancelled tasks in the total. Running, waiting, failed, cancelled and review states have separate counts. A cancellation request leaves a running task in progress until the service observes the stop.

- **Task flow** draws recorded dependencies from left to right. Tasks in the same column may run independently, subject to approval and concurrency limits. Select a node to jump to its card. Missing or circular dependencies are listed separately.
- **Team activity** in the top-right chat menu shows the main assistant and workers. Select **Running only** to narrow the worker list. Live previews use the current run ID. Without a matching event, a preview can be empty even while a task runs.
- **Recent activity** lists up to 100 persisted project events received by the desktop, newest first. Filter to task events to trace dispatch, cancellation and acceptance. A run ending alone does not imply success.
- **Delivery summary** groups results awaiting review and accepted results. Expand it to load recorded artifacts, verification flags and available Git branch statistics and uncommitted paths. Refresh after external edits. Missing evidence is flagged. Review the task diff before merging.
- **Issues and reviews** links failures, uncertain outcomes, blocked dependencies, changed inputs, pending approvals and results awaiting acceptance to their task cards. Follow a blocking dependency to inspect the prerequisite. For failures, expand the task history to inspect recorded output. For uncertain results, check the latest attempt and record your findings before choosing a resolution.

### Reliability and recovery

| Situation | What happens |
| --- | --- |
| Git reports another spelling of a directory | Repository detection resolves directory aliases. Tests compare physical directory identity across Linux, macOS and Windows. |
| Local service is unavailable | The desktop tries the local binary automatically once per mounted session. Concurrent starts share one attempt. Use the start button to try again. Closing the window leaves the service running. |
| Event stream disconnects | While the service is reachable, the desktop reconnects with backoff from 0.5 to 15 seconds and uses the last applied project cursor. A 45-second idle watchdog covers stalled streams. A full app restart starts replay from zero. Temporary text and console frames do not advance the cursor and may be lost. |
| A task has an uncertain outcome | Open **Tasks → Review uncertain results**. Inspect attempts, artifacts, local files and running processes. Record your findings, then choose retry, pending acceptance or cancellation. The desktop reads the record again before submitting. A changed attempt requires a new review. |

**Avoid retrying an uncertain task until you rule out partial writes and an active process.** Pending acceptance still requires review. Reconnecting the event stream does not reattach a CLI process. See [Recover recorded processes](#recover-recorded-processes) for the owner-lock recovery command.

### Desktop tests

From `desktop/`, run `npm run typecheck`, `npm run build`, then `npm test` with a graphical display. Headless Linux CI uses `xvfb-run -a npm test`. The Electron tests use isolated state and a simulated loopback service. Desktop cases cover large chat histories, search, keyboard navigation, compact dark layout and reduced motion. The stream test covers replay, cursor handling and live frames. These checks do not exercise paid assistants.

### Important notes

- **An execution whose end becomes unobservable is recorded as `unknown`.** Terminal events determine success and failure.
- Workstave uses **your own harness configuration** (provider, endpoint, keys). It does not override it. Never commit API keys or tokens.
- Tests that talk to a real harness are **opt-in and billable**: they only run with `WORKSTAVE_REAL_HARNESS=1`.
- Verification so far: local tests run on Windows (amd64); GitHub Actions runs build, vet and race tests on Ubuntu, macOS and Windows. Other architectures are cross-compile checked only.

### Pause dispatching

`workstave run` currently creates sessions in the `default` work. Use `workstave pause -work default [-db PATH]` to block new dispatch authorizations, including while a run is executing, and `workstave unpause -work default [-db PATH]` to allow them again. Pausing does not stop runs that were already authorized.

### Wait for a Conversation reply

Create a Work and Conversation, then run the Daemon in one terminal.

```powershell
workstave work create -id review -harness codex -db ./workstave.db
workstave conversation create -work review -id requirements -db ./workstave.db
workstave daemon -db ./workstave.db
```

Send a message from another terminal. `-wait` requires an active Daemon for the same database and returns the persisted processing conclusion and associated reply. A failed or unknown result returns exit code 1.

```powershell
workstave ask -wait -conversation requirements -message request-1 -prompt "Review the release requirements." -db ./workstave.db
```

Ctrl+C ends client waiting with exit code 130. The Daemon owns the accepted execution. Repeat the same message ID and prompt to retrieve its existing result or continue waiting.

### Tasks, Status, Events & Desktop Client

```powershell
workstave status -work review -db ./workstave.db
workstave notifications -work review -db ./workstave.db
workstave events -work review -after 0 -db ./workstave.db
workstave task create -work review -title "Draft spec" -goal "Write TSV header spec" -harness codex -db ./workstave.db
workstave task list -work review -db ./workstave.db
workstave task accept -id <task-id> -db ./workstave.db
workstave task cancel -id <task-id> -db ./workstave.db
workstave task reconcile -id <task-id> -resolution retry -note "Verified no partial writes" -db ./workstave.db
```

`workstave daemon` listens on a loopback HTTP/SSE port by default (`-listen 127.0.0.1:0`) and writes `daemon.json` (`0600`) in the database directory. CLI commands automatically route through this loopback API when the Daemon is active (`ask -wait` subscribes via SSE). The thin desktop prototype under `desktop/` reads `daemon.json` exclusively in its Electron main process and forwards API/SSE calls via Context Bridge without exposing the bearer token to the renderer.

### Recover recorded processes

`workstave recover -db PATH` checks each unfinished Run's recorded PID and OS start identity. A matching live process keeps its Run unfinished and blocks conflicting dispatch. Missing identities, exited processes and mismatches produce `unknown`. Inspection errors are reported. The current stdio adapters report reattach as unsupported. A process observed alive at startup may subsequently exit, and another explicit recovery can inspect it again.

### Build and test

Requires Go 1.26.11 or newer. The harness CLIs are only needed for the opt-in real-harness tests.

```
go vet ./...
go test ./...
```

`go test -race ./...` additionally needs CGO and a C compiler.

### License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

## 简体中文

Workstave 是一个使用 Go 编写、处于早期阶段的本地优先持久化工作运行时。目标是让多个独立对话共享同一项工作（Work），并通过同一个控制器协调不同 Agent Harness（目前支持 Claude Code、Codex CLI 与 Pi CLI）的会话。

**项目处于实验阶段。** Electron 桌面端和 CLI 共用本地 Go 服务。可直接查看[桌面端快速开始](#桌面端快速开始)。

- Claude Code CLI、Codex CLI 与 Pi CLI 的最小驱动（`internal/harness/claudecode`、`internal/harness/codex`、`internal/harness/codex/appserver`、`internal/harness/pi`）。
- 跨平台的进程树终止与启动身份核验（`internal/procgroup`）：Linux/macOS 使用进程组，Windows 使用 Job Object + `taskkill /T /F`。
- 仅依据终态事件的运行结果分类（`internal/outcome`）。
- SQLite 持久化存储（`internal/store`，schema v10）：Work、Conversation、Mailbox、版本化 WorkFact、Main Run、Task Contract、细粒度依赖引用、文件/Git 产物与游标事件流。
- 统一 Runner、Workflow 与 Git Worktree 隔离（`internal/runner`、`internal/workflow`、`internal/worktree`），支持共享 Work 的 Main 处理、跨 Harness Worker 委派、Join 推进、Unknown 对账与运行中取消。
- 带 Bearer 鉴权的回环 HTTP/JSON + SSE Daemon API（`internal/daemonapi`），供 CLI 与薄 Electron 桌面端（`desktop/`）共用。

### 桌面端快速开始

在仓库根目录使用 Go 1.26.11、Node.js 22 和 npm。需要隔离分支时请安装 Git。至少安装 Claude Code、Codex 或 Pi 中的一个，并在对应命令行中登录。Windows 用户请把第一条命令的输出路径改为 `bin/workstave.exe`。

```sh
go build -o bin/workstave ./cmd/workstave
cd desktop
npm ci
npm run build
npm start
```

1. 点击左上角 **W → 环境检查**，查看本地服务、Git、可执行文件或备用 Go 环境、助手和项目目录。配置后点击**刷新**。检测到助手程序不代表账号已登录、模型可用或有可用额度。
2. 需要修改代码时，先打开**项目设置**并选择仓库目录。普通对话可直接输入目标，首次发送时会自动创建项目和对话。点击示例只会填入草稿。
3. 在**任务**页输入目标即可创建任务。默认标题取目标首行的前 48 个字符。展开**更多设置**可指定标题、验收标准、助手和模型。
4. 点击聊天窗口右上角的**实时协作**，查看任务依赖、最近输出、可用的运行时长、助手上报的用量和 Git 改动。可以批准任务、申请取消或验收结果。发出取消请求后仍需等待进程实际停止。

### 从目标到任务

- **首次启动**时，跟随空白工作台上的三步引导，也可以跳过，稍后点击**重新查看引导**。在 **W → 环境检查** 中，从自动检测到的助手中选择新项目默认助手。如果默认助手不再可用，应用会回退到可用助手。账号登录和密钥仍由对应的命令行工具管理。
- **新建项目**时，试着输入“帮我开发一个天气看板，包含预报”。应用按本地规则建议项目名，你可以改名。创建后，原文进入对话草稿，确认发送才会调用助手。
- **创建任务**时，选择代码审查、修复缺陷、补充测试或编写文档，模板会追加可编辑的目标和验收标准。应用根据已安装的助手、项目协作名单和本项目已验收任务中的关键词给出建议。点击**采用建议**才会切换助手。

### 继续工作与更新

- **恢复上次工作**可从提示条或命令面板打开。正常关闭或刷新窗口时，应用按状态目录在本机保存上次项目的会话、标签、当前视图和面板状态。恢复时跳过失效会话，不会重新执行任务。
- **任务提醒**会在当前项目中已观察到的任务变为待验收、已完成、执行失败或结果未确认时出现。点击提示条进入任务页。在 **W → 环境检查** 开启后台系统通知后，通知只显示状态。应用需保持打开，系统也需允许通知。
- **检查更新**可在 **W → 环境检查** 手动触发，也可开启启动时和每隔 24 小时自动检查。自动检查和系统通知默认关闭。源码版、Linux 和其他不支持自动安装的版本会检查 GitHub Releases，并提供发布页入口供手动更新，不会改动本地源码。
- **安装版更新**需要已签名的 macOS 应用或通过 Squirrel.Windows 安装的应用，以及配套的公开发布文件。检查时会向 [Electron 更新服务](https://update.electronjs.org/) 提供平台、架构和应用版本。有兼容更新时自动下载，下次重启时安装。点击**重启并安装**前请保存工作。

### 桌面端导航与快捷键

点击左侧导航栏的 **⌘** 按钮，或按 **Ctrl+K** 打开命令面板。输入“主题”“环境检查”等关键词即可找到操作。快捷键仅在 Workstave 窗口获得焦点时生效，macOS 可用 **⌘** 代替 **Ctrl**。其他对话框打开或输入法正在组字时，快捷键会让出按键。

| 快捷键 | 操作 |
| --- | --- |
| Ctrl+K | 打开或关闭命令面板 |
| Ctrl+F | 按标题或 ID 搜索当前项目的对话，按 ID 或目录路径搜索未归档项目 |
| Ctrl+N | 连接正常时在当前项目新建对话 |
| Ctrl+1 / 2 / 3 / 4 / 5 | 依次切换到消息、任务、共识、成员、项目文件 |
| Ctrl+Shift+F | 跨项目搜索消息正文 |
| Ctrl + 反引号 | 显示或隐藏执行终端 |
| ↑ / ↓ 和 Enter | 选择并打开搜索结果，或执行命令 |
| 搜索时按 Esc | 清空关键词，再按一次关闭 |

Ctrl+F 高亮匹配的标题，Ctrl+Shift+F 搜索消息正文。两种搜索均不包含已归档内容。草稿按状态目录、项目和对话分别保存在本机，未加密。点击输入框中的 × 可清除当前草稿。

### 使用桌面工作台

- **项目文件**打开当前项目的工作目录。逐层展开文件夹，点击不超过 256 KiB 的 UTF-8 文本文件即可只读预览。文件树跳过符号链接及 `.git`、`.ssh`、`.env` 等常见私密路径，其他文件仍可能包含敏感信息。外部修改后可点击**刷新**。
- **Git 改动**可从有独立工作分支的任务卡片查看。按文件展开，在**统一视图**和**并排对比**之间切换。行号和增删统计仅涵盖已返回的补丁内容，补丁截断时可能有改动未显示。
- **会话标签**在同一项目打开两个对话后出现。聚焦标签后，用左右方向键切换，按 Delete 关闭。关闭标签保留对话和草稿。
- **面板尺寸**可拖动会话列表边缘、协作侧栏边缘和终端上边缘调整。聚焦分隔条后按方向键，每次调整 16 像素。双击或按 Enter 恢复默认值。尺寸偏好保存在本机，并随窗口可用空间调整。
- **跨项目搜索消息**需要更新本地服务。输入最多 128 个字符后提交，按字面子串匹配，ASCII 英文字母不区分大小写。每页 40 条，最新消息优先。选中结果后打开对应对话，在顶部显示命中片段，包含尚未加载的历史消息。
- **收藏与置顶**可独立使用。在项目菜单点击 ☆ 收藏，点击 ↑ 置顶。置顶项目优先，其后是收藏项目。勾选**仅看收藏**可筛选菜单。偏好按状态目录保存在本机。

### 阅读长对话

- 向上翻阅时，新回复不会把阅读位置拉回底部。点击**回到最新消息**恢复跟随。本地服务支持分页时，可按需加载更早的消息。
- 助手回复支持 Markdown 表格、标题、引用、列表和围栏代码块。宽表格和代码可在气泡内横向滚动。长代码可展开，复制按钮会复制完整代码。
- 首次读取未缓存的对话时显示骨架屏。刷新已有缓存的对话时保留原内容。开启系统“减少动态效果”后，界面会关闭装饰性过渡和动画。
- 桌面端使用系统字体和统一的字号、间距与焦点样式。可从左侧导航栏或命令面板切换深浅主题。聊天区域较窄时，输入框移到操作按钮上方，方便编辑多行草稿。

### 跟踪多助手协作

按 **Ctrl+2** 打开当前项目的**任务**页。进度条显示已验收任务数占全部任务的比例，分母包含已取消任务。执行中、等待中、失败、取消和待核对等状态分别计数。请求取消后，在服务确认进程停止前，运行中的任务仍计入执行中。

- **任务流程**按已记录的依赖关系从左向右排列。同列任务可以独立执行，实际派发仍受审批和并发限制。点击节点跳到任务卡片。缺失或循环依赖单独列出。
- 从聊天页右上角打开**实时协作**，查看主助手和执行任务的助手。勾选**仅看执行中**可筛选任务列表。实时预览按本次执行编号匹配，暂时没有对应输出时，任务仍可能在运行。
- **最近执行记录**按从新到旧的顺序展示桌面端收到的最近 100 条项目持久事件。可筛选任务事件，追踪派发、取消和验收。本次执行结束并不代表任务成功。
- **成果汇总**收集待验收和已验收的结果。展开后读取交付产物、校验状态，以及可用的 Git 分支改动统计和未提交文件路径。外部修改后可手动刷新。部分记录不可用时会显示提示，合并前请在任务卡片查看具体差异。
- **异常与待办**集中列出执行失败、结果不明、依赖受阻、共识变更待重验、待批准和待验收的任务。点击任务标题可跳到对应卡片，也可直接定位阻塞它的前置任务。执行失败时可展开执行记录查看已有输出。结果不明时，先核对最新一次执行并记录检查结论，再选择处理方式。

### 稳定性与恢复

| 场景 | 处理方式 |
| --- | --- |
| Git 返回的目录写法不同 | 解析目录别名，在 Linux、macOS 和 Windows 上按实际目录身份校验。 |
| 本地服务不可用 | 桌面端在本次打开期间最多自动尝试一次本地可执行文件。并发启动请求共用一次启动操作。仍无法连接时可手动点击启动。关闭窗口后服务继续运行。 |
| 实时连接中断 | 服务可达时，按 0.5 至 15 秒的退避间隔重连，从当前项目上次收到的游标补收持久事件。连续 45 秒没有数据会触发重连。完全重启应用后从头回放。临时文本和控制台输出不推进游标，断线期间可能丢失。 |
| 任务结果未确认 | 打开**任务 → 核对执行结果**，查看执行记录、交付产物、本地文件和进程。填写核对说明，再选择重新执行、标记待验收或取消。提交前会再次读取记录，执行记录变化时需重新核对。 |

**重试前请确认原进程已停止，并检查是否已有部分写入。** 标记待验收后仍需验收。事件流重连无法接管原有 CLI 的标准输入输出。命令行恢复需取得状态目录的独占锁，详见[恢复已记录的进程](#恢复已记录的进程)。

### 桌面端测试

进入 `desktop/`，依次运行 `npm run typecheck`、`npm run build` 和 `npm test`。Electron 测试需要图形环境，无显示器的 Linux CI 使用 `xvfb-run -a npm test`。测试使用独立目录和模拟本地服务，覆盖长对话、搜索、键盘导航、窄窗口深色布局、减少动态效果、断流回放、游标和临时事件，不调用付费助手。

### 重要说明

- **执行结束时若未观察到终态，记录为 `unknown`。** 成功与失败依据终态事件。
- Workstave 使用**你自己的 Harness 配置**（provider、endpoint、密钥），不会覆盖它。请不要提交 API Key 或令牌。
- 会连接真实 Harness 的测试**需要主动开启且会产生费用**：只有设置 `WORKSTAVE_REAL_HARNESS=1` 才会运行。
- 目前的验证情况：本机在 Windows（amd64）运行测试；GitHub Actions 在 Ubuntu、macOS 和 Windows 上运行 build、vet 与 race 测试。其他架构只做了交叉编译检查。

### 暂停派发

目前 `workstave run` 创建的 Session 属于 `default` Work。使用 `workstave pause -work default [-db PATH]` 阻止新的派发授权；即使 Run 正在执行也可以提交暂停。使用 `workstave unpause -work default [-db PATH]` 恢复派发。暂停不会停止此前已获授权的 Run。

### 等待 Conversation 回复

创建 Work 和 Conversation，然后在一个终端启动 Daemon。

```powershell
workstave work create -id review -harness codex -db ./workstave.db
workstave conversation create -work review -id requirements -db ./workstave.db
workstave daemon -db ./workstave.db
```

从另一个终端发送消息。`-wait` 要求同一数据库已有运行中的 Daemon，返回持久化处理结论与关联回复。失败或未知结果返回退出码 1。

```powershell
workstave ask -wait -conversation requirements -message request-1 -prompt "检查发布验收要求。" -db ./workstave.db
```

Ctrl+C 以退出码 130 结束客户端等待，已受理执行由 Daemon 持有。使用相同消息 ID 和原提示再次执行，可取得已有结果或继续等待。

### 任务、状态、事件流与桌面端

```powershell
workstave status -work review -db ./workstave.db
workstave notifications -work review -db ./workstave.db
workstave events -work review -after 0 -db ./workstave.db
workstave task create -work review -title "起草规范" -goal "输出 TSV 表头规范" -harness codex -db ./workstave.db
workstave task list -work review -db ./workstave.db
workstave task accept -id <task-id> -db ./workstave.db
workstave task cancel -id <task-id> -db ./workstave.db
workstave task reconcile -id <task-id> -resolution retry -note "确认无残留写入" -db ./workstave.db
```

`workstave daemon` 默认绑定回环地址（`-listen 127.0.0.1:0`）并在数据库目录写入 `0600` 权限的 `daemon.json`。Daemon 运行时，CLI 命令自动经本地 HTTP/JSON + SSE 通信（`ask -wait` 通过 SSE 订阅结果）。`desktop/` 下的薄 Electron 桌面端仅在主进程读取 `daemon.json` 并经 Context Bridge 转发，令牌不暴露给渲染进程。

### 恢复已记录的进程

`workstave recover -db PATH` 核对未完成 Run 保存的 PID 与操作系统启动身份。匹配的存活进程保留未完成 Run，并阻止冲突派发。缺失身份、进程退出或身份不匹配时记为 `unknown`，查询失败会报告原因。当前 stdio adapter 的重连能力为 Unsupported。启动时观察到的进程之后仍可能退出，可再次执行恢复进行检查。

### 构建与测试

需要 Go 1.26.11 或更新版本。只有主动开启的真实 Harness 测试才需要安装对应的 CLI。

```
go vet ./...
go test ./...
```

`go test -race ./...` 另外需要 CGO 和 C 编译器。

### 许可证

基于 Apache License 2.0 授权，详见 [LICENSE](LICENSE)。
