# OpenAI-Compatible API Plan

Status: In Progress

## Sequence

1. Inspect current HTTP API route registration, request models, server state, and tests.
2. Add OpenAI compatibility types and handlers in the HTTP API package.
3. Wire routes for `/v1/models` and `/v1/chat/completions`.
4. Add focused tests for model listing, chat prompt rendering, response shape, and unsupported streaming behavior.
5. Run Go formatting and targeted tests, then broader `go test ./...` if practical.

## Work Packages

- HTTP API implementation in `lib/httpapi/openai.go` and route registration in `lib/httpapi/server.go`.
- Focused tests in `lib/httpapi/openai_test.go`.
- OpenAPI schema regeneration in `openapi.json`.
- User-facing usage notes in `README.md`.

## Likely Files

- `lib/httpapi/*`
- `openapi.json` if generated schema changes are required
- `README.md` for endpoint usage documentation

## Validation

- `go test ./lib/httpapi`
- `go test ./...`
- Manual curl smoke against a local server if implementation is practical within the turn

## Risks

- AgentAPI conversations are stateful, while OpenAI chat completions are typically request-scoped.
- Codex TUI output includes status/footer text that may need existing message parsing to filter correctly.
- Streaming compatibility may require SSE delta translation and can be deferred with a clear error.

## Rollback

Revert the route wiring and new compatibility files/tests.
