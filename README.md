# Workstave

[English](#english) | [简体中文](#简体中文)

## English

Workstave is an early-stage, local-first persistent work runtime written in Go. The goal is to let several independent conversations share one Work, and to coordinate sessions of different agent harnesses (currently Claude Code, Codex CLI, and Pi CLI) through a single controller.

**Status: experimental.** Core P0-A, P0-B, and initial P0-C vertical slices are implemented, along with a local loopback Daemon HTTP/SSE API and an experimental thin Electron desktop client (`desktop/`). It is not yet a polished end-user product. What exists today:

- Minimal drivers for Claude Code CLI, Codex CLI, and Pi CLI (`internal/harness/claudecode`, `internal/harness/codex`, `internal/harness/codex/appserver`, `internal/harness/pi`).
- Cross-platform process-tree termination (`internal/procgroup`): process groups on Linux and macOS, Job Object + `taskkill /T /F` on Windows, plus OS process start-identity checks.
- Run outcome classification from terminal events only (`internal/outcome`).
- A SQLite store (`internal/store`, schema v10) for Works, Conversations, Mailbox, versioned WorkFacts, Main Runs, Task Contracts, fine-grained input refs, file/git artifacts, and cursor-ordered Work events.
- Unified Runner & Workflow orchestration (`internal/runner`, `internal/workflow`, `internal/worktree`) supporting shared-Work Main processing, cross-Harness Worker delegation, Join unblocking, reconciliation, and active Worker cancellation.
- Authenticated loopback HTTP/JSON + SSE Daemon API (`internal/daemonapi`) used automatically by CLI commands and the thin Electron desktop client (`desktop/`).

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

Requires Go 1.26 or newer. The harness CLIs are only needed for the opt-in real-harness tests.

```
go vet ./...
go test ./...
```

`go test -race ./...` additionally needs CGO and a C compiler.

### License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

## 简体中文

Workstave 是一个使用 Go 编写、处于早期阶段的本地优先持久化工作运行时。目标是让多个独立对话共享同一项工作（Work），并通过同一个控制器协调不同 Agent Harness（目前支持 Claude Code、Codex CLI 与 Pi CLI）的会话。

**状态：实验阶段。** P0-A、P0-B 及 P0-C 最小纵向切片已落地，包含本地回环 Daemon HTTP/SSE API 与实验性薄 Electron 桌面端原型（`desktop/`），目前仍不能作为成熟产品使用。已有内容：

- Claude Code CLI、Codex CLI 与 Pi CLI 的最小驱动（`internal/harness/claudecode`、`internal/harness/codex`、`internal/harness/codex/appserver`、`internal/harness/pi`）。
- 跨平台的进程树终止与启动身份核验（`internal/procgroup`）：Linux/macOS 使用进程组，Windows 使用 Job Object + `taskkill /T /F`。
- 仅依据终态事件的运行结果分类（`internal/outcome`）。
- SQLite 持久化存储（`internal/store`，schema v10）：Work、Conversation、Mailbox、版本化 WorkFact、Main Run、Task Contract、细粒度依赖引用、文件/Git 产物与游标事件流。
- 统一 Runner、Workflow 与 Git Worktree 隔离（`internal/runner`、`internal/workflow`、`internal/worktree`），支持共享 Work 的 Main 处理、跨 Harness Worker 委派、Join 推进、Unknown 对账与运行中取消。
- 带 Bearer 鉴权的回环 HTTP/JSON + SSE Daemon API（`internal/daemonapi`），供 CLI 与薄 Electron 桌面端（`desktop/`）共用。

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

需要 Go 1.26 或更新版本。只有主动开启的真实 Harness 测试才需要安装对应的 CLI。

```
go vet ./...
go test ./...
```

`go test -race ./...` 另外需要 CGO 和 C 编译器。

### 许可证

基于 Apache License 2.0 授权，详见 [LICENSE](LICENSE)。
