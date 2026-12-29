# Workstave 客户端接入

[TypeScript](typescript/) 和 [Python](python/) 客户端通过本机 HTTP 和 SSE 连接已有的 Go 宿主。两者都保留协议中的字段名。当前预览版从仓库源码安装，建议将宿主和客户端固定到同一提交。这里没有独立的 Workstave 服务程序。

## 先跑一遍离线协作

准备 Go 1.26.11、Node.js 22 或更高版本、Python 3.10 或更高版本。以下命令在仓库根目录执行，首次安装需要下载依赖。Python 基础客户端只使用标准库。

```sh
npm --prefix sdk/typescript install --ignore-scripts --no-package-lock
npm --prefix sdk/typescript test
python3 -m unittest discover -s sdk/python -v
WORKSTAVE_SDK_TEST=1 go test -v -count=1 ./examples/sdk
```

[联测宿主](../examples/sdk/integration_test.go)为每个客户端创建临时数据库和回环端口，注册两个离线执行器。客户端暂停派发、提交消息、恢复派发并用原 ID 重放，接着批准检查任务、核实表头、验收并从指定游标续读。可直接查看 [TypeScript 流程](typescript/integration.mjs)和 [Python 流程](python/integration.py)。只有联测宿主预先注册了这两个示例执行器。

## 连接自己的应用

在 [Go 宿主](../README.md#embed-in-go)中设置 `Config.ListenAddr` 为 `"127.0.0.1:0"`。由宿主通过 `url, token := rt.Endpoint()` 获取连接信息，并通过私有通道交给受信任的本机进程。不要把令牌放进网页、源码或日志。下面假设已经有一个对话，且宿主提供 `url`、`token`、对话 ID 和本次输入的稳定消息 ID。真实执行器可能计费。

### TypeScript

完成上面的构建后，从自己的 Node.js 项目运行 `npm install /path/to/workstave/sdk/typescript`。该包使用 ESM，直接调用 Node.js 内置的 `fetch`。

```ts
import { Workstave } from "@workstave/sdk";

export async function review(url: string, token: string, chatID: string, messageID: string) {
  const api = new Workstave(url, token);
  const answer = await api.ask(chatID, messageID, "检查 CSV 表头", AbortSignal.timeout(30_000));
  return answer.reply?.Body;
}
```

### Python

在应用自己的虚拟环境中运行 `python3 -m pip install /path/to/workstave/sdk/python`。

```python
from workstave import Workstave


def review(url, token, chat_id, message_id):
    api = Workstave(url, token)
    answer = api.ask(chat_id, message_id, "检查 CSV 表头", timeout=30)
    return answer.get("reply", {}).get("Body")
```

### 调用约定

| 操作 | TypeScript | Python | 处理方式 |
| --- | --- | --- | --- |
| 连接检查 | `health` | `health` | 访问失败可从 `WorkstaveError.status` 读取 HTTP 状态码。 |
| 创建工作与对话 | `createWork`、`createConversation` | `create_work`、`create_conversation` | 使用宿主已配置的执行器，保存返回的 `ID`。 |
| 消息 | `send`、`waitMessage`、`ask` | `send`、`wait_message`、`ask` | `send` 返回入队记录。`ask` 等待处理结论，失败或结果未知时从 `ProcessingError.answer` 读取原始记录。 |
| 读取任务 | `tasks`、`task`、`waitTask` | `tasks`、`task`、`wait_task` | 检查 `task.state`、`approval_pending` 和 `needs_revalidation`，等待返回时可能仍需人工处理。 |
| 创建与审批 | `createTask`、`approve`、`accept` | `create_task`、`approve`、`accept` | 直接创建即授权执行。主助手提案可设为手动审批。验收前先核实结果并传入控制器代次。 |
| 暂停与核对 | `setPaused`、`cancel`、`reconcile` | `set_paused`、`cancel`、`reconcile` | 暂停只阻止新派发。取消后仍要检查最终状态。未知结果需先核对外部影响。 |
| 事件 | `events`、`stream` | `events`、`stream` | 处理完持久帧再保存 `cursor`，重连时传入 `after`。实时片段没有持久游标。 |

默认等待时限为 60 秒。等待超时后，凭原消息 ID 继续查询。提交阶段遇到网络故障时，先查 `mailbox`。若确需重放，请复用同一对话、消息 ID 和正文。每条新输入使用新 ID。任务重放使用稳定的 `op_id`。

TypeScript 的 `stream` 是异步生成器，可用 `for await` 读取并用 `break` 退出。Python 提前停止读取时，用 `with contextlib.closing(api.stream(work_id)) as frames:` 释放连接。两个客户端都由调用方决定何时重连。

### 可选的只读 MCP 服务

在独立虚拟环境里，从仓库根目录运行 `python3 -m pip install "./sdk/python[mcp]"`，再把下面的函数接到宿主自己的进程生命周期。

```python
from workstave import Workstave
from workstave_mcp import create_server


def serve(url, token, work_id):
    server = create_server(Workstave(url, token), work_id)
    server.run(transport="stdio")
```

`create_server` 只构造服务。宿主指定唯一的 Work，MCP 调用者不能切换。`workstave_status` 返回队列和计数，`workstave_tasks` 返回任务 ID、状态与审批标记，`workstave_events(after)` 返回持久事件元数据。工具不提供写入、执行、原始事件内容或工作目录。只连接可信的 MCP 客户端，任务 ID 也可能包含业务信息。

在上面的虚拟环境中运行 `WORKSTAVE_SDK_TEST=1 WORKSTAVE_MCP_TEST=1 go test -count=1 -v ./examples/sdk` 可通过进程内 MCP 会话检查三个工具。外部 MCP 应用的配置和进程托管需要单独验证。

## 协议范围

客户端覆盖上面的常用流程。[OpenAPI](../protocol/openapi.json) 还提供事实历史、拓扑、用量和 Git 操作等接口。使用 `python3 sdk/typescript/generate_types.py` 可从同一份协议重新生成 TypeScript 数据类型。协议变更后请一并更新示例和测试。
