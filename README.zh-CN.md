# APIdapter — Raycast 的 DeepSeek V4 Flash 兼容层

[产品网站与下载](https://p1ac4.github.io/apidapter/zh/) · [English](README.md)

**让 AI client 正确、完整地使用 model。**

APIdapter 是一个开源、local-first 的 `Model Compatibility Runtime`。它用于修复 AI client 与 model provider 即使都声明兼容 OpenAI API，仍然存在的语义差异。

当 DeepSeek V4 Flash 能在 Raycast 中回答，但 streaming reasoning 或 multi-turn tool calls 无法正确工作时，可以使用 APIdapter。

> **项目状态：** [v0.1.0](https://github.com/p1ac4/APIdapter/releases/tag/v0.1.0) 是首个公开的 Raycast vertical-slice release。它仍属于 pre-release software，尚不适合 production use。

## 当前支持路径

v0.1.0 有意只支持一条明确路径：

```text
Raycast Custom Provider
        │ OpenAI Chat Completions
        ▼
APIdapter on 127.0.0.1
        │ DeepSeek Chat Completions
        ▼
https://api.deepseek.com/chat/completions
        │
        ▼
deepseek-v4-flash
```

当前 runtime 提供：

- `POST /chat/completions` 与 `GET /healthz`；
- 立即 flush 的 SSE forwarding 和 Raycast reasoning 实时刷新；
- non-streaming reasoning translation；
- 将 cancellation 传递到 upstream request；
- `developer` 到 `system` 的 message normalization；
- tool-call assistant message 的 non-null content；
- 调用 DeepSeek 前移除 thinking-mode `tool_choice`；
- 跨 Raycast tool turn 的 bounded in-memory `reasoning_content` replay；
- 稳定的 OpenAI-style local/upstream error object；
- 不持久化 API key 的 bearer-token pass-through；
- 不包含内容的 operational logs。

DeepSeek 要求 thinking-mode tool call 后必须回传 `reasoning_content`，而 Raycast 当前不会回传该字段。APIdapter 只保留这部分协议必需状态，并通过 TTL、tool-call 数量和 bytes 三重边界限制其占用。参见 [DeepSeek thinking-mode contract](https://api-docs.deepseek.com/guides/thinking_mode/)。

## 快速开始

要求：macOS。请从 [v0.1.0 release](https://github.com/p1ac4/APIdapter/releases/tag/v0.1.0) 下载对应架构的 binary 和 checksum。Apple silicon 使用：

```bash
curl -LO https://github.com/p1ac4/APIdapter/releases/download/v0.1.0/apidapter_v0.1.0_darwin_arm64
curl -LO https://github.com/p1ac4/APIdapter/releases/download/v0.1.0/apidapter_v0.1.0_checksums.txt
grep ' apidapter_v0.1.0_darwin_arm64$' apidapter_v0.1.0_checksums.txt | shasum -a 256 -c -
chmod +x apidapter_v0.1.0_darwin_arm64
./apidapter_v0.1.0_darwin_arm64 --version
```

Intel Mac 请下载 `apidapter_v0.1.0_darwin_amd64`，并在验证和启动命令中替换文件名。GitHub Release 下载不会保留 executable bit，因此必须执行 `chmod +x`。

如需从 source 构建，请安装 Go 1.24 或更高版本：

```bash
git clone https://github.com/p1ac4/APIdapter.git
cd APIdapter
go test ./...
go build -o apidapter ./cmd/apidapter
./apidapter serve --config examples/config.json
```

检查 daemon：

```bash
curl http://127.0.0.1:48765/healthz
```

然后把 `examples/raycast-providers.yaml` 复制到 Raycast Custom Provider 配置，并将 `REPLACE_WITH_YOUR_DEEPSEEK_API_KEY` 替换为自己的 key。完整步骤和 security boundary 见 [Raycast 设置](docs/raycast.md)。

也可以不使用配置文件，直接使用安全默认值运行：

```bash
./apidapter
```

无需修改 JSON，也可以直接 override loopback address 或 port：

```bash
./apidapter serve --listen 127.0.0.1:49000
```

只验证配置而不启动 server：

```bash
./apidapter validate-config --config examples/config.json
```

通过 binary 查看完整 command 与 option：

```bash
./apidapter --help
./apidapter help serve
./apidapter validate-config --help
./apidapter --version
```

## Configuration

```json
{
  "listen": "127.0.0.1:48765",
  "upstream_url": "https://api.deepseek.com/chat/completions",
  "state": {
    "ttl": "30m",
    "max_entries": 256,
    "max_bytes": 33554432
  }
}
```

v0.1.0 只允许 loopback listener 和官方 DeepSeek Chat Completions upstream，否则 fail closed。未知 JSON field 会被拒绝。

Request policy 由用户控制：合法的 `thinking`、`reasoning_effort` 和 `max_tokens` 会被保留。DeepSeek V4 Flash 支持 1M context 和最高 384K output，但公开示例不会静默请求最大 output，因为 output 会计费。提高 `max_tokens` 前请查看最新的 [DeepSeek model details and pricing](https://api-docs.deepseek.com/quick_start/pricing/)。

## Credential 与 Data Boundary

Raycast 将配置的 bearer token 发送给 APIdapter，APIdapter 再转发至 `api.deepseek.com`，不会保存 token。

Raycast Custom Provider 文件会以 literal value 保存 key，请使用正常的 user-only filesystem permission 保护该文件，绝不能提交到 Git。

APIdapter 默认不记录或持久化 prompt、response、tool arguments 或 credential。它只在 memory 中保存 provider 要求的 reasoning state，并在 TTL 到期或容量需要时提前清除。重启 APIdapter 会清空全部 state。

## 当前限制

- 只支持 Raycast、`deepseek-v4-flash` 和官方 DeepSeek endpoint。
- 不包含 Vision、VS Code、Warp、Anthropic API、Responses API、multi-provider routing、UI 和自动后台安装。
- Raycast 只会发送所选 AI Extensions 暴露的 tools。APIdapter 负责兼容这些 tools，不会自行增加 search、filesystem 或其他 tools。
- active tool loop 中重启 daemon 会丢失必要 reasoning state；如果收到 `reasoning_state_missing`，请新建 Raycast chat。
- v0.1.0 仍是 pre-release software，尚不适合 production use。

## 验证

```bash
gofmt -w .
go test ./...
go test -race ./...
go vet ./...
./scripts/build-release.sh v0.1.0
```

默认 suite 是 deterministic 的，不调用 live model provider。它覆盖两步 Raycast-style tool loop、response translation、state bounds、cancellation、upstream errors 和 interrupted SSE stream。

GitHub Actions 会在每次 push 和 pull request 上执行 formatting、重复 tests、race detector、vet 和 release artifact verification。推送 `v*` tag 后会再次执行这些检查，构建两个 macOS binary、验证 checksums，并创建或更新对应 GitHub Release。Maintainer 必须在推送 release tag 前完成真实 Raycast tool-loop 检查。

## 参与贡献

提交改动前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。Security-sensitive finding 请按照 [SECURITY.md](SECURITY.md) 处理。

## License

APIdapter 使用 [Apache License 2.0](LICENSE)。
