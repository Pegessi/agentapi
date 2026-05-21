# OpenAI-Compatible API Validation

Status: Done

## Commands

- `gofmt -w lib/httpapi/openai.go lib/httpapi/openai_test.go lib/httpapi/server.go`
- `go run main.go server --print-openapi dummy > openapi.json`
- `go test ./lib/httpapi`
- `go test ./...`
- `curl -fsS http://127.0.0.1:3284/v1/models`
- `curl` schema check for `/v1/chat/completions` with `tools`, `tool_choice`, `parallel_tool_calls`, and `extra_body`

## Results

- `go test ./lib/httpapi`: passed.
- `go test ./...`: passed.
- `GET /v1/models` smoke: passed against the restarted local `agentapi-codex` service.
- OpenAI advanced-field schema check: passed validation and returned the expected 400 for unsupported streaming instead of 422 for unknown fields.

## Skipped

- Live `POST /v1/chat/completions` smoke was not run to avoid consuming a real Codex model call. The endpoint is covered by focused HTTP tests using a fake conversation.
