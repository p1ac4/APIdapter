# Raycast Custom Provider Setup

APIdapter v0.1.0 connects Raycast Custom Provider to the official DeepSeek V4 Flash Chat Completions API.

## 1. Start APIdapter

Build and start the daemon:

```bash
go build -o apidapter ./cmd/apidapter
./apidapter serve --config examples/config.json
```

The default listener is `127.0.0.1:48765`. Confirm it is ready:

```bash
curl http://127.0.0.1:48765/healthz
```

To use another loopback port, either change `listen` in JSON or pass a CLI override:

```bash
./apidapter serve --config examples/config.json --listen 127.0.0.1:49000
```

The `base_url` in Raycast must use the same address and port.

## 2. Configure Raycast

Copy `examples/raycast-providers.yaml` to:

```text
~/.config/raycast/ai/providers.yaml
```

Replace `REPLACE_WITH_YOUR_DEEPSEEK_API_KEY` with your own DeepSeek API key, then reload Raycast's custom providers.

The key remains in Raycast's YAML file as a literal value. APIdapter receives it in the `Authorization` header, forwards it only to `https://api.deepseek.com/chat/completions`, and does not save or log it. Keep the YAML file private and never commit it.

## 3. Select the Model and Tools

Choose `DeepSeek V4 Flash` in Raycast AI Chat. Type `@` in the composer to add the AI Extension whose tools the model should use.

APIdapter does not add tools. If an AI Extension is not selected or Raycast does not expose a tool, the model cannot call it through APIdapter.

## Reasoning and Output Controls

The example explicitly enables thinking with `reasoning_effort: high`. You may change it to `low` or `max`.

You may also add a numeric `max_tokens` value under `additional_parameters`. DeepSeek documents 384000 as the maximum, not a recommended default. Larger output limits can increase latency and cost.

## Troubleshooting

### `missing_authorization`

Raycast did not send a bearer token. Check the `api_keys` entry and the model's `provider` mapping.

### `reasoning_state_missing`

APIdapter no longer has the reasoning state for an earlier tool call, usually because the daemon restarted or the configured TTL/capacity was exceeded. Start a new Raycast chat.

### `upstream_stream_interrupted`

DeepSeek closed a streaming response before sending `[DONE]`. Retry the request. If it repeats, check network connectivity and upstream service status.

### Tools are unavailable

Confirm that the Raycast model has `abilities.tools.supported: true`, then add the required AI Extension with `@` in the conversation.
