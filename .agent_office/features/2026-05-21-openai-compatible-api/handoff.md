# OpenAI-Compatible API Handoff

Status: Done

## Summary

Implemented a minimal OpenAI-compatible API layer:

- `GET /v1/models`
- `POST /v1/chat/completions` for non-streaming requests

The chat endpoint renders OpenAI messages into a prompt, sends it through the current AgentAPI conversation, waits for the agent to return to stable, and responds with an OpenAI-shaped `chat.completion` payload.

## Changed Files

- `lib/httpapi/openai.go`
- `lib/httpapi/openai_test.go`
- `lib/httpapi/server.go`
- `openapi.json`
- `README.md`
- `.agent_office/features/2026-05-21-openai-compatible-api/*`

## Validation

- `go test ./lib/httpapi`: passed.
- `go test ./...`: passed.
- `GET /v1/models` smoke on local port `3284`: passed.
- `/v1/chat/completions` accepts common OpenAI fields sent by clients such as `tools`, `tool_choice`, `parallel_tool_calls`, and `extra_body`; `stream: true` still returns a clear 400.

## Git Status

- Branch: `feat/openai-compatible-api`
- Commit: not created.
- Working tree: dirty with intended feature files.

## Risks

- The compatibility endpoint is stateful because it uses the existing terminal session.
- `stream: true` returns a clear 400 and is not implemented yet.
- Tool calls, response schemas, logprobs, embeddings, and multimodal content are not implemented.
