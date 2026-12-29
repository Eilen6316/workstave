# Workstave 协作协议

**兼容草案 · HTTP /v1 · 简体中文**

Workstave 让多个对话围绕同一项工作协作。主助手提议变更，控制器核对依据、版本和权限，执行者交付结果。即使切换模型或重启进程，接手方仍能知道哪些事实已确认、哪些任务待验收、哪些操作必须先核对。

本目录包含协议定义、示例与一致性用例，Go 宿主可通过[根包](../README.md)启动服务。接入现有服务时需要服务地址和访问令牌。TypeScript 和 Python 应用可使用[仓库中的客户端](../sdk/README.md)。独立实现协议时，可自行选择语言、存储和执行器。

## 从哪里开始

| 目标 | 入口 | 第一步 |
| --- | --- | --- |
| 接入已有服务 | [OpenAPI 3.1](openapi.json) | 导入单文件定义，设置实际回环地址和 Bearer 令牌，用 `GET /v1/health` 验证连接。 |
| 开发主助手适配器 | [提案格式](schemas/main-reply.schema.json) · [示例](examples/main-reply.json) | 先验证返回值的结构，再由控制器核实来源、权限和版本。 |
| 复用任务协作逻辑 | [核心规范](PROTOCOL.md) · [一致性用例](conformance.json) | 先跑通同一消息的重复提交、执行与验收分离、结果不明后的核对。 |
| 处理通知与重连 | [事件流样例](examples/events.sse) | 只保存已处理的持久事件游标。 |

## 用已有服务观察任务

下面的函数只读取任务状态。将它放在能访问本地服务的可信应用进程中。`baseURL` 由宿主应用提供，例如 `http://127.0.0.1:8080`，端口仅作示意。不要把令牌写入源码、日志或网页。

```js
async function readTask(baseURL, token, taskID) {
  const url = new URL("/v1/tasks/" + encodeURIComponent(taskID), baseURL)
  if (url.protocol !== "http:" ||
      !["127.0.0.1", "localhost", "[::1]"].includes(url.hostname)) {
    throw new Error("需要本地服务地址")
  }
  const response = await fetch(url, {
    headers: { Authorization: "Bearer " + token },
    redirect: "error",
    signal: AbortSignal.timeout(10000)
  })
  if (!response.ok) throw new Error("Workstave HTTP " + response.status)
  const { task, runs, dependency } = await response.json()
  const run = (runs ?? []).find(r => r.run_id === task.current_run_id)
  return {
    state: task.state,
    outcome: run?.outcome ?? null,
    dependency: dependency.status,
    needsRevalidation: task.needs_revalidation
  }
}
```

[完整交互样例](examples/http-flow.json) 展示一次 CSV 表头检查。输入经主助手转成一条已确认的需求和一个待批准任务。执行器报告 `completed` 后，任务仍为 `pending_acceptance`。验收通过后，任务才进入 `completed`。样例省略轮询过程，数据为构造值。实际发送消息、派发和批准任务可能调用付费执行器。

## 兼容范围

本草案根据 [Workstave 9abd555](https://github.com/Eilen6316/workstave/tree/9abd555e699cd5ec7e7bf35b8e776fd07051f5a3) 提取。草案编号仅用于标识本包，未代表上游发布。接口定义覆盖该快照注册的 42 个 HTTP 操作，包括可选的 Git 和用量查询。接入方可以只实现需要的部分，并标明支持范围。

- 按原始 JSON 字段大小写读写。创建工作返回 `ID`，任务和事件使用 `work_id`。部分空列表可返回 `null`。
- `schemas/main-reply.schema.json` 与内核共用同一份严格输出约束。它与 HTTP 创建任务的请求格式不同。宿主注册自定义执行器时，会在本实例的提案格式中扩展 `delegations[].harness` 枚举。执行器可从 `Request.OutputSchema` 读取当次约束。静态文件只列出内置名称。
- [行为用例](conformance.json) 的 `given`、`when`、`then` 是测试场景，不是可发送的请求。在仓库根目录运行 `go test -v -count=1 ./conformance` 可验证全部场景，测试不调用付费执行器。
- [Apache License 2.0](../LICENSE)
