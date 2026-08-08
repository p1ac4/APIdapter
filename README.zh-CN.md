# APIdapter

[English](README.md)

**让 AI client 正确、完整地使用不同 model。**

APIdapter 是一个开源、local-first 的 `Model Compatibility Runtime`。它位于 AI client 与 model provider 之间，用来修复双方即使都声称兼容 OpenAI API，仍然存在的语义差异。

> **项目状态：** 当前处于产品规划和仓库初始化阶段，尚无可运行版本。

## 为什么需要 APIdapter

许多软件的 Custom Model 功能只能配置 base URL、API key 和 model name。这足以完成基础对话，但现代 agent workflow 还依赖大量尚未统一的行为：

- reasoning 和 thinking control 使用不同的 request shape 与 effort level；
- 不同 model 接受的 message role 和 token-limit field 不一致；
- 部分 reasoning model 会拒绝常见的 `tool_choice` 等字段；
- tool-call message 可能要求 assistant content 不能为 null；
- provider-specific reasoning state 可能必须跨 tool turn 保留并回传；
- streaming protocol 对 text、reasoning 和 tool-call arguments 的分片方式不同；
- client 声明支持某种 capability，但其 request loop 并未完整实现。

这些差异可能静默关闭模型能力、隐藏 reasoning output、破坏流式 tool call，或者只在多轮 agent 运行后才产生错误。

APIdapter 的目标是让这些兼容决策显式、可测试并可复用。

## APIdapter 做什么

APIdapter 计划提供：

- client-specific request normalization；
- model-specific request/response transformation；
- reasoning effort 与 thinking mode mapping；
- 包括 reasoning state replay 在内的 stateful tool-call compatibility；
- text、reasoning、usage 和 tool-call streaming translation；
- 稳定的 client-facing error normalization；
- 脱敏 diagnostics 与可复现 compatibility fixtures；
- versioned compatibility profiles 与 conformance results。

预期的本地 data path 是：

```text
Raycast / VS Code / 其他 AI clients
                  │ client dialect
                  ▼
             APIdapter
       profile · transform · state
                  │ model dialect
                  ▼
DeepSeek / OpenAI / Anthropic / 其他 providers
```

初始 local runtime 不支持 request 来源于 remote backend、因而无法访问用户 localhost endpoint 的 client。

## 初始 Compatibility Target

首个 release 不追求大量但浅层的 provider coverage，而是先完成一条完整、可验证的路径：

- 一个同时作为本地 daemon 和 CLI 的 Go single binary；
- 使用外部 secret reference 的 validated JSON configuration；
- OpenAI Chat Completions-compatible localhost endpoint；
- Raycast Custom Models 与 VS Code Custom Endpoint client profiles；
- DeepSeek V4 Flash model profile；
- 正确的 SSE streaming、cancellation、reasoning 和多轮 tool calls；
- 以 deterministic offline fixtures 为基础的 opt-in live tests。

## Configuration Model

最小配置模型包含三个概念：

- `client`：AI client 实际发送什么、期望接收什么；
- `model`：model provider 实际接受什么、返回什么；
- `route`：使用哪组 compatibility behavior 连接两端。

daemon 持有 runtime state。未来的 desktop UI、extension、sidecar 和 SDK 都应使用同一个 control API，避免形成多个 source of truth。

## 不是另一个通用 AI Gateway

APIdapter 与通用 AI gateway 的起点不同。

| APIdapter 聚焦 | 初期 non-goals |
| --- | --- |
| Client-to-model semantic compatibility | 广泛的 provider aggregation |
| 多轮 reasoning 与 tool state | 基于成本的 routing 和 load balancing |
| Streaming 与 error shape correctness | Semantic caching |
| 可复现的 compatibility profiles | Token resale |
| Local-first diagnostics 与 privacy | Enterprise control plane |
| 显式 endpoint integration | System-wide TUN proxy 或 TLS interception |

这些 non-goals 不属于当前公开的产品范围。

## Design Principles

- **Correctness before breadth：** 验证完整的 client/model path，而不是罗列大量未测试 provider。
- **Profiles before hidden branches：** compatibility behavior 必须可检查、可 versioning。
- **Deterministic by default：** 默认测试不能依赖 live provider。
- **Local-first and secret-safe：** 默认不持久化 prompt/response，绝不记录 credential。
- **Bounded state：** 只保留协议正确运行所必需的 conversation state。
- **Evidence-driven scope：** 只有真实 incompatibility 和 fixture 能证明必要时才增加复杂度。

## 参与贡献

项目尚不适合宣称 production-ready，也不鼓励现在就扩张大量 provider。早期贡献应聚焦可复现的 compatibility evidence、sanitized fixtures、specification review，以及上文定义的初始 compatibility target。

提交改动前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。Security-sensitive finding 请按照 [SECURITY.md](SECURITY.md) 处理。

## License

APIdapter 使用 [Apache License 2.0](LICENSE)。
