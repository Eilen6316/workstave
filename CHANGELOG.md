# 发布说明

## v0.1.0 Developer Preview（未发布）

本次预览面向希望在自己应用中复用多助手协作的开发者。当前从源码接入，尚未创建版本标签，也未发布到 npm 或 PyPI。协议路径仍为 `/v1`，预览期的公共 API 可能变动。

### 首次体验

在仓库根目录运行 `go test -v -count=1 ./examples/...`。五个示例使用临时 SQLite 数据库和脚本执行器，无需模型账号。首次运行需要下载 Go 模块。

| 目标 | 示例 |
| --- | --- |
| 提交一条消息并取得回复 | [基础调用](examples/basic/example_test.go) |
| 让独立对话共享确认过的需求 | [共享工作](examples/shared-work/example_test.go) |
| 审批委派并验收协作者的结果 | [多助手协作](examples/multi-agent/example_test.go) |
| 重启后继续等待原消息 | [恢复工作](examples/recovery/example_test.go) |
| 注册自己的执行器 | [自定义执行器](examples/custom-harness/example_test.go) |

### 新增与变更

- **Go 内核**提供 `Ask`、`WaitMessage` 和 `WaitTask`。等待超时后可用原 ID 查询。执行结果未知时必须先核对，不能假定已成功。
- **执行器**由每个运行实例通过 `AdditionalHarnesses` 和 `NewHarness` 配置。允许在同一个 Work 中使用不同名称的主助手和协作者。重启时请恢复相同的注册配置。
- **协议**保留 [42 个 HTTP 操作](protocol/openapi.json)和 [SSE 样例](protocol/examples/events.sse)。[20 个行为场景](protocol/conformance.json)可通过 `go test -v -count=1 ./conformance` 运行。
- **[TypeScript 和 Python 客户端](sdk/README.md)**支持常用消息、任务、验收和事件流程。可选的 Python MCP 服务仅公开一个 Work 的状态、任务与事件元数据。

### 从旧版迁移

桌面应用与 Workstave CLI 已移除。请先停止旧进程并备份状态目录。由宿主调用 `workstave.Start` 打开原数据库，再通过 `Work` 取回现有项目。宿主负责生命周期、执行器配置和访问令牌。启动会恢复可派发的工作，真实执行可能计费。默认关闭 HTTP，需要跨语言调用时显式开启回环监听。

### 验证边界

CI 使用真实 SQLite、Go 宿主、本地 HTTP 和脚本执行器。客户端联测在 Linux 上运行。真实模型的响应质量、付费执行器及外部 MCP 应用未在本轮验证。详细接入方式见[项目说明](README.md)和[客户端指南](sdk/README.md)。
