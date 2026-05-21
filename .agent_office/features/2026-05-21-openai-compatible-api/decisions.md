# OpenAI-Compatible API Decisions

Status: In Progress

## Decisions

- Use a minimal compatibility subset first: `/v1/models` and non-streaming `/v1/chat/completions`.
- Keep the compatibility endpoint backed by the current AgentAPI session instead of creating a second agent/session layer.
- Serialize `/v1/chat/completions` through the server lock while waiting for the agent to finish so concurrent prompts do not interleave in the stateful terminal session.
