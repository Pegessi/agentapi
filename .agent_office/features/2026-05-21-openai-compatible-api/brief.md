# OpenAI-Compatible API Brief

Status: In Progress

## User Request

Add an OpenAI-style API surface on top of AgentAPI so existing OpenAI-compatible clients can send a simple chat completion request to the currently running agent.

## Goal

Expose a small compatibility layer for:

- `GET /v1/models`
- `POST /v1/chat/completions`

The first target is non-streaming chat completions that map a request's messages into one user prompt, send it through the existing AgentAPI conversation path, wait for the agent to become stable, and return an OpenAI-shaped response.

## Constraints

- Preserve existing AgentAPI endpoints and behavior.
- Reuse the existing in-memory terminal/session machinery.
- Keep compatibility honest: unsupported OpenAI fields may be accepted and ignored, but core response shape must match common OpenAI SDK expectations.
- Do not change the running local service contract unexpectedly.

## Non-Goals

- Full OpenAI API compatibility across tool calls, JSON schema response format, images, logprobs, embeddings, or assistants.
- Stateless per-request conversations.
- Authentication enforcement.

## Done When

- `/v1/models` returns an OpenAI-style models list.
- `/v1/chat/completions` accepts simple OpenAI chat requests and returns `choices[0].message.content`.
- Unsupported `stream: true` is handled clearly unless implemented.
- Tests cover the compatibility request/response shape and prompt rendering behavior.
- Project validation passes or any failures are recorded.

## Mode Decision

Solo Mode. The change is a small, tightly coupled HTTP API addition in the existing server layer.
