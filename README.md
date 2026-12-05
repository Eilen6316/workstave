# Workstave

[English](#english) | [简体中文](#简体中文)

## English

Workstave is an early-stage, local-first persistent work runtime written in Go. The goal is to let several independent conversations share one Work, and to coordinate sessions of different agent harnesses (currently Claude Code and Codex CLI) through a single controller.

**Status: experimental.** The project is in its first milestone (a unified session runtime). It is not usable as a product yet. What exists today:

- Minimal drivers for the Claude Code CLI and the Codex CLI (`internal/harness/claudecode`, `internal/harness/codex`, `internal/harness/codex/appserver`).
- Cross-platform process-tree termination (`internal/procgroup`): process groups on Linux and macOS, `taskkill /T /F` on Windows.
- Run outcome classification from terminal events only (`internal/outcome`).
- A SQLite store for sessions, native bindings and runs (`internal/store`) and a first runner (`internal/runner`).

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

Workstave 是一个使用 Go 编写、处于早期阶段的本地优先持久化工作运行时。目标是让多个独立对话共享同一项工作（Work），并通过同一个控制器协调不同 Agent Harness（目前是 Claude Code 与 Codex CLI）的会话。

**状态：实验阶段。** 项目处于第一个里程碑（统一的 Session 运行时），目前还不能作为产品使用。已有内容：

- Claude Code CLI 与 Codex CLI 的最小驱动（`internal/harness/claudecode`、`internal/harness/codex`、`internal/harness/codex/appserver`）。
- 跨平台的进程树终止（`internal/procgroup`）：Linux 和 macOS 使用进程组，Windows 使用 `taskkill /T /F`。
- 仅依据终态事件的运行结果分类（`internal/outcome`）。
- 用于保存 Session、Native Binding 和 Run 的 SQLite 存储（`internal/store`）以及第一个 runner（`internal/runner`）。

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
