# Workstave

[简体中文](#简体中文) · [SDKs and MCP](sdk/README.md) · [发布说明](CHANGELOG.md) · [Protocol](protocol/PROTOCOL.md) · [OpenAPI](protocol/openapi.json) · [Main reply schema](protocol/schemas/main-reply.schema.json)

Workstave is an experimental collaboration protocol and embeddable Go runtime for agents. Independent conversations share a durable Work. A controller checks proposals against versioned facts, delegates tasks, and tracks execution separately from acceptance. Your application owns the interface and the process lifecycle.

For opt-in remote Worker execution, see the [experimental PostgreSQL queue](cluster/README.md).
The embedding host keeps SQLite ownership and acceptance decisions.

## Offline quick start

From this checkout, run `go test -v -count=1 ./examples/...`. The [five examples](examples/) run the actual kernel with local scripted adapters and temporary databases. No model account is needed. Run `go test -v -count=1 ./conformance` for the protocol scenarios.

## Embed in Go

Use a 64-bit Go 1.26.11 toolchain. Add the module to your host project with `go get github.com/Eilen6316/workstave@main`. Pin the resolved version in your module. No separate Workstave process is required.

```go
package host

import (
	"context"
	"errors"

	"github.com/Eilen6316/workstave"
)

// StartProject creates a new Work in a fresh state directory.
// The caller owns the returned runtime and must call Close.
func StartProject(ctx context.Context, dbPath, projectDir string) (*workstave.Runtime, error) {
	rt, err := workstave.Start(ctx, workstave.Config{DBPath: dbPath})
	if err != nil {
		return nil, err
	}
	if err := rt.CreateWork(ctx, "review", "codex", projectDir); err != nil {
		return nil, errors.Join(err, rt.Close())
	}
	if err := rt.CreateConversation(ctx, "review", "requirements"); err != nil {
		return nil, errors.Join(err, rt.Close())
	}
	return rt, nil
}
```

Pass a long-lived application context to `Start`. Use a dedicated directory for the SQLite file. A second owner of that directory is rejected. To resume an existing Work, call `Start` with the original database and use `rt.Work(ctx, "review")`. Startup recovers interrupted runs and resumes eligible queued work. Call `Close` to cancel and drain, or `Wait` to observe termination.

Use `rt.Ask(ctx, conversationID, messageID, body)` for a single request and reply. A timeout stops the wait. Call `WaitMessage` with the same message ID to resume. `WaitTask` returns a task when it needs a decision or reaches a terminal state. Check the returned state before acting.

To submit a message asynchronously, use `rt.Send(ctx, "requirements", "msg-1", "Review the export requirements")`. Reuse the message ID and body on retry. Read `rt.Mailbox(ctx, "msg-1")` for the processing result and `rt.History(ctx, "requirements")` for replies. The [embedding tests](runtime_test.go) exercise the full flow with an injected harness.

### Execution and controls

- Built-in adapters use the locally configured `codex`, `claude-code` or `pi` harness. Install and sign in to the corresponding tool before dispatching real work. Real runs may cost money. Set `Config.AdditionalHarnesses` to register extra names in this instance. Provide `Config.NewHarness` for all names you use, including any built-ins. The factory must return an adapter matching the requested name.
- Use `SetDelegationPolicy` with `"manual"` to require approval for Main's proposals. `CreateTask` is a direct authorization by the host. Set a stable `OpID` for retries. Check `Tasks`, `Runs` and `Artifacts` before `AcceptTask`.
- `SetPaused` stops new dispatch authorizations. `CancelTask` requests termination. Wait for the recorded outcome. An unobserved terminal event means `unknown` and requires reconciliation before retrying.
- Eligible Git-backed tasks use isolated worktrees. SQLite state, native bindings, event cursors and task records persist across restarts. Reattaching to a live stdio process is unsupported.

### Optional local API

Set `Config.ListenAddr` to `"127.0.0.1:0"` to enable loopback HTTP/JSON and SSE. Retrieve the URL and bearer token with `rt.Endpoint()`. The runtime also writes `daemon.json` in the state directory while serving. Keep the token private. With the default empty address, there is no listener or discovery file.

The [protocol directory](protocol/) contains the independent specification, [example exchange](protocol/examples/http-flow.json), [SSE frames](protocol/examples/events.sse) and [conformance scenarios](protocol/conformance.json). The [TypeScript and Python SDKs](sdk/README.md) implement common message, task and event flows. The optional Python MCP server exposes read-only metadata for one Work. For other operations, generate clients from [OpenAPI](protocol/openapi.json) and connect to a running host. Go integrations can import `github.com/Eilen6316/workstave/protocol` for `OpenAPI()` and `MainReplySchema()` without importing the runtime.

## 简体中文

Workstave 是一套实验性的多助手协作协议和可嵌入的 Go 内核。多个对话可以共享同一个 Work 下的事实和任务，各自保留独立历史。控制器校验提案、版本与权限，执行成功后还要单独验收。

如需把已授权的 Worker 任务派发到其他进程，可使用[实验性 PostgreSQL 队列](cluster/README.md)。本地宿主仍独占 SQLite 状态并负责验收。队列支持租约、跨执行核对、检查点、配额和可选的 WASI 离线工具沙箱。

### 快速体验

在仓库根目录运行 `go test -v -count=1 ./examples/...`，可在没有 API Key 的情况下体验[五个示例](examples/)。第一次使用需要下载 Go 依赖。运行 `go test -v -count=1 ./conformance` 验证 [20 个协议场景](protocol/conformance.json)。

`rt.Ask(ctx, conversationID, messageID, body)` 把提交与等待合并为一次调用。超时只结束等待，可凭原 ID 调用 `WaitMessage`。`WaitTask` 在任务需要批准、重验、验收、核对或已经结束时返回，宿主仍需核对具体状态。建议为等待操作设置截止时间。

### 接入方式

- **Go 应用**可直接导入根包。上面的示例展示如何创建工作和对话。`Start` 接收应用生命周期上下文，默认只在进程内运行。每个状态目录只能有一个运行实例，释放前调用 `Close` 并检查返回错误。
- **TypeScript 和 Python** 可按[客户端指南](sdk/README.md)连接本机 Go 宿主。可选的 Python MCP 服务只读取指定 Work 的状态、任务和事件摘要。
- **其他语言**可从 [OpenAPI](protocol/openapi.json) 生成客户端。由 Go 宿主设置 `ListenAddr: "127.0.0.1:0"` 并通过 `Endpoint()` 获取本地地址和令牌。接入示例见[协议指南](protocol/README.md)。
- **独立实现协议**可从[核心规范](protocol/PROTOCOL.md)、[主助手提案格式](protocol/schemas/main-reply.schema.json)和[一致性用例](protocol/conformance.json)开始。

当前为 [v0.1.0 Developer Preview 开发版](CHANGELOG.md)，从源码接入。

### 从旧版迁移

桌面应用和 Workstave 命令行入口已移除。先关闭旧版进程并备份状态目录，再由宿主使用原 SQLite 路径启动。已存在的项目直接用 `Work` 读取，无需重复创建。启动后会恢复符合条件的待处理工作，可能触发付费执行。模型配置和登录仍由各自的执行器管理。

`Send` 只确认消息入队，处理结论查看 `Mailbox` 的 `Result`。需要人工批准时，将主助手的委派策略设为 `manual`。宿主直接调用 `CreateTask` 代表授权。运行结果不明时先核对外部影响，再调用 `ReconcileTask`。进程仍存活时不能重新接管原有标准输入输出流。

## Development

```sh
go build ./...
go vet ./...
go test ./...
go test -race -count=1 ./...
```

The race detector requires CGO and a C compiler. Real-harness tests are opt-in, billable and disabled by default. See [AGENTS.md](AGENTS.md) before contributing.

[Apache License 2.0](LICENSE)
