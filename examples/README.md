# 离线体验

在仓库根目录运行 `go test -v -count=1 ./examples/...`。使用 Go 1.26.11，首次下载 Go 依赖需要联网。示例在临时目录中使用真实的 SQLite、控制器和任务调度逻辑，助手由确定性的本地适配器模拟。无需安装外部模型工具或配置密钥。

| 目录 | 运行一项 | 要观察的结果 |
| --- | --- | --- |
| [basic](basic/example_test.go) | `go test -v ./examples/basic` | `Ask` 返回持久化的回复 |
| [shared-work](shared-work/example_test.go) | `go test -v ./examples/shared-work` | 第二个对话读取 CSV 事实，历史中只包含本对话消息 |
| [multi-agent](multi-agent/example_test.go) | `go test -v ./examples/multi-agent` | 主助手委派、人工批准、执行者提交表头、宿主验收 |
| [recovery](recovery/example_test.go) | `go test -v ./examples/recovery` | 停止后重开同一数据库，按原操作 ID 完成已排队的消息 |
| [release-review](release-review/example_test.go) | `go test -v -count=1 ./examples/release-review` | 从 JWT 改为 Cookie，拒绝过期结果，核对写入后丢失的回执，验收两个交付物后再执行联测 |
| [custom-harness](custom-harness/example_test.go) | `go test -v ./examples/custom-harness` | 注册并调用自定义名称的执行器 |

复制到自己的项目时，优先参考最后一个独立示例。`internal/demo` 仅供本目录测试使用。对运行结果不明、过期输入、消息幂等和事件续读的检查见[一致性测试](../conformance/)。


## 需求修改与故障恢复

release-review 用四个脚本角色模拟主助手、后端、前端和测试。后端在真正写入临时文件后等待，前端提交旧版本结果。用户在此时修改需求。预期日志中会出现一次 `injected loss of terminal event`。这是主动丢弃执行回执，实际子进程中断测试见 [PostgreSQL 可靠性检查](../cluster/RELIABILITY.md)。

宿主确认后端已停止并检查文件，再明确允许重写。验收后的结果应为 `backend=Cookie`、`frontend=Cookie` 和 `contracts agree`。最后用事件回放确认三项任务已变化，旧 Run 保留 unknown。演示验证的是接口约定的一致性，不提供登录系统，也不调用付费模型。
