# APIdapter

[简体中文](README.zh-CN.md)

**Make AI clients speak to models correctly.**

APIdapter is an open-source, local-first `Model Compatibility Runtime`. It sits between AI clients and model providers to repair the semantic differences that remain after both sides claim to support an OpenAI-compatible API.

> **Project status:** planning and repository bootstrap. There is no runnable release yet.

## Why APIdapter

Custom model support is often limited to a base URL, API key, and model name. That is enough for basic chat, but modern agent workflows depend on behavior that is not standardized across providers:

- reasoning and thinking controls use different request shapes and effort levels;
- models accept different message roles and token-limit fields;
- some reasoning models reject otherwise common fields such as `tool_choice`;
- tool-call messages may require non-null assistant content;
- provider-specific reasoning state may need to be preserved across tool turns;
- streaming protocols can split text, reasoning, and tool-call arguments differently;
- clients advertise capabilities that their request loop does not fully implement.

These mismatches can silently disable model capabilities, hide reasoning output, corrupt streaming tool calls, or cause failures only after several agent turns.

APIdapter makes those compatibility decisions explicit, testable, and reusable.

## What APIdapter Does

APIdapter is designed to provide:

- client-specific request normalization;
- model-specific request and response transformation;
- reasoning effort and thinking-mode mapping;
- stateful tool-call compatibility, including reasoning-state replay;
- text, reasoning, usage, and tool-call streaming translation;
- stable client-facing error normalization;
- redacted diagnostics and reproducible compatibility fixtures;
- versioned compatibility profiles and conformance results.

The intended local data path is:

```text
Raycast / VS Code / other AI clients
                  │ client dialect
                  ▼
             APIdapter
       profile · transform · state
                  │ model dialect
                  ▼
DeepSeek / OpenAI / Anthropic / other providers
```

The initial local runtime does not support clients whose requests originate from a remote backend that cannot reach the user's localhost endpoint.

## Initial Compatibility Target

The first release targets one complete, verifiable path rather than broad but shallow provider coverage:

- a single Go binary running as a local daemon and CLI;
- validated JSON configuration with external secret references;
- an OpenAI Chat Completions-compatible localhost endpoint;
- Raycast Custom Models and VS Code Custom Endpoint client profiles;
- a DeepSeek V4 Flash model profile;
- correct SSE streaming, cancellation, reasoning, and multi-turn tool calls;
- opt-in live tests backed by deterministic offline fixtures.

## Configuration Model

The minimum configuration model contains three concepts:

- `client`: what an AI client sends and expects;
- `model`: what a model provider accepts and returns;
- `route`: which compatibility behavior connects the two.

The daemon owns runtime state. Future desktop UIs, extensions, sidecars, and SDKs should use the same control API instead of introducing separate sources of truth.

## Not Another General AI Gateway

APIdapter starts at a different boundary from general AI gateways.

| APIdapter focuses on | Initial non-goals |
| --- | --- |
| Client-to-model semantic compatibility | Broad provider aggregation |
| Multi-turn reasoning and tool state | Cost-based routing and load balancing |
| Streaming and error-shape correctness | Semantic caching |
| Reproducible compatibility profiles | Token resale |
| Local-first diagnostics and privacy | Enterprise control planes |
| Explicit endpoint integration | System-wide TUN proxying or TLS interception |

These non-goals are outside the current public product scope.

## Design Principles

- **Correctness before breadth:** verify complete client/model paths instead of listing many untested providers.
- **Profiles before hidden branches:** compatibility behavior should be inspectable and versioned.
- **Deterministic by default:** normal tests must not depend on live providers.
- **Local-first and secret-safe:** do not persist prompts or responses by default; never log credentials.
- **Bounded state:** retain only protocol state required for correct conversation behavior.
- **Evidence-driven scope:** add complexity only when real incompatibilities and fixtures require it.

## Contributing

The project is not yet ready for production-use claims or broad provider additions. Early contributions should focus on reproducible compatibility evidence, sanitized fixtures, specification review, and the initial compatibility target described above.

Read [CONTRIBUTING.md](CONTRIBUTING.md) before proposing changes. Security-sensitive findings should follow [SECURITY.md](SECURITY.md).

## License

APIdapter is licensed under the [Apache License 2.0](LICENSE).
