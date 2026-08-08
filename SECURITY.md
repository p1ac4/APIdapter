# Security Policy

APIdapter handles AI traffic that may contain source code, prompts, tool results, credentials, and other sensitive data. Security and privacy failures should be treated as product correctness failures.

## Supported Versions

APIdapter is currently pre-release and has no supported production version. This policy will be updated when v0.1.0 is published.

## Reporting a Vulnerability

Do not publish vulnerability details, credentials, private prompts, or unredacted traffic captures in a public issue.

Once the repository is published on GitHub, use GitHub private vulnerability reporting when available. If no private reporting channel is available, open a minimal issue requesting private maintainer contact without including exploit details.

A useful report includes:

- the affected revision or version;
- the client, provider, and API path involved;
- impact and realistic attack conditions;
- minimal reproduction steps using sanitized data;
- suggested mitigations, if known.

## Sensitive Data Expectations

- API keys and credentials must never be committed or written to normal logs.
- Prompt and response content must not be persisted by default.
- Provider-required reasoning replay state must remain in memory, bounded by TTL, entry count, and bytes.
- Diagnostic traces must be explicitly enabled and visibly marked.
- Fixtures must be synthetic or irreversibly sanitized.
- Security-sensitive transformations must fail closed when correctness cannot be established.
