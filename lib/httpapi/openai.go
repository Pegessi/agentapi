package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	st "github.com/coder/agentapi/lib/screentracker"
	"github.com/coder/agentapi/lib/util"
	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/xerrors"
)

const openAIChatCompletionTimeout = 10 * time.Minute

type OpenAIModel struct {
	ID      string `json:"id" doc:"Model identifier."`
	Object  string `json:"object" doc:"Object type, always 'model'."`
	Created int64  `json:"created" doc:"Unix timestamp when this model entry was created."`
	OwnedBy string `json:"owned_by" doc:"Owner of the model entry."`
}

type OpenAIModelsResponse struct {
	Body struct {
		Object string        `json:"object" doc:"Object type, always 'list'."`
		Data   []OpenAIModel `json:"data" nullable:"false" doc:"Available models."`
	}
}

type OpenAIChatMessage struct {
	_       struct{}        `json:"-" additionalProperties:"true"`
	Role    string          `json:"role" doc:"Message role, such as system, developer, user, assistant, or tool."`
	Content json.RawMessage `json:"content,omitempty" doc:"Message content. String content and arrays of text content parts are supported."`
	Name    string          `json:"name,omitempty" doc:"Optional participant name."`
}

type OpenAIChatCompletionRequestBody struct {
	_           struct{}            `json:"-" additionalProperties:"true"`
	Model       string              `json:"model" doc:"Requested model name. AgentAPI routes the request to the currently running agent."`
	Messages    []OpenAIChatMessage `json:"messages" minItems:"1" nullable:"false" doc:"Conversation messages to send to the agent."`
	Stream      bool                `json:"stream,omitempty" doc:"Whether to stream the response. Streaming is not yet supported by this compatibility endpoint."`
	Temperature *float64            `json:"temperature,omitempty" doc:"Accepted for OpenAI client compatibility and ignored."`
	MaxTokens   *int                `json:"max_tokens,omitempty" doc:"Accepted for OpenAI client compatibility and ignored."`
}

type OpenAIChatCompletionRequest struct {
	Body OpenAIChatCompletionRequestBody `json:"body"`
}

type OpenAIChatCompletionMessage struct {
	Role    string `json:"role" doc:"Message role, always 'assistant'."`
	Content string `json:"content" doc:"Assistant response content."`
}

type OpenAIChatCompletionChoice struct {
	Index        int                         `json:"index" doc:"Choice index."`
	Message      OpenAIChatCompletionMessage `json:"message" doc:"Assistant message."`
	FinishReason string                      `json:"finish_reason" doc:"Reason the completion finished."`
}

type OpenAIUsage struct {
	PromptTokens     int `json:"prompt_tokens" doc:"Prompt token count. AgentAPI does not currently receive token counts from CLI agents, so this is 0."`
	CompletionTokens int `json:"completion_tokens" doc:"Completion token count. AgentAPI does not currently receive token counts from CLI agents, so this is 0."`
	TotalTokens      int `json:"total_tokens" doc:"Total token count. AgentAPI does not currently receive token counts from CLI agents, so this is 0."`
}

type OpenAIChatCompletionResponse struct {
	Body struct {
		ID      string                       `json:"id" doc:"Completion identifier."`
		Object  string                       `json:"object" doc:"Object type, always 'chat.completion'."`
		Created int64                        `json:"created" doc:"Unix timestamp when the response was created."`
		Model   string                       `json:"model" doc:"Model requested by the caller, or the running agent type if omitted."`
		Choices []OpenAIChatCompletionChoice `json:"choices" nullable:"false" doc:"Completion choices."`
		Usage   OpenAIUsage                  `json:"usage" doc:"Token usage placeholder."`
	}
}

func (s *Server) getOpenAIModels(ctx context.Context, input *struct{}) (*OpenAIModelsResponse, error) {
	created := s.clock.Now().Unix()
	modelID := s.openAIModelID()

	resp := &OpenAIModelsResponse{}
	resp.Body.Object = "list"
	resp.Body.Data = []OpenAIModel{
		{
			ID:      modelID,
			Object:  "model",
			Created: created,
			OwnedBy: "agentapi",
		},
	}
	return resp, nil
}

func (s *Server) createOpenAIChatCompletion(ctx context.Context, input *OpenAIChatCompletionRequest) (*OpenAIChatCompletionResponse, error) {
	if input.Body.Stream {
		return nil, huma.Error400BadRequest("streaming chat completions are not yet supported by AgentAPI's OpenAI compatibility endpoint")
	}

	prompt, err := renderOpenAIChatPrompt(input.Body.Messages)
	if err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}

	model := strings.TrimSpace(input.Body.Model)
	if model == "" {
		model = s.openAIModelID()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	startMessages := s.conversation.Messages()
	startIndex := len(startMessages)

	if err := s.conversation.Send(FormatMessage(s.agentType, prompt)...); err != nil {
		if errors.Is(err, st.ErrMessageValidationChanging) {
			return nil, huma.Error409Conflict("agent is currently running and cannot accept a chat completion request")
		}
		return nil, xerrors.Errorf("failed to send chat completion request: %w", err)
	}

	if err := s.waitForOpenAICompletion(ctx); err != nil {
		if errors.Is(err, util.WaitTimedOut) {
			return nil, huma.Error504GatewayTimeout("timed out waiting for agent response")
		}
		return nil, xerrors.Errorf("failed while waiting for agent response: %w", err)
	}

	agentMessage, ok := latestAgentMessageAfter(s.conversation.Messages(), startIndex)
	if !ok {
		return nil, huma.Error502BadGateway("agent finished without producing a response")
	}

	content := cleanOpenAIResponseContent(agentMessage.Message)
	now := s.clock.Now()

	resp := &OpenAIChatCompletionResponse{}
	resp.Body.ID = fmt.Sprintf("chatcmpl-agentapi-%d", now.UnixNano())
	resp.Body.Object = "chat.completion"
	resp.Body.Created = now.Unix()
	resp.Body.Model = model
	resp.Body.Choices = []OpenAIChatCompletionChoice{
		{
			Index: 0,
			Message: OpenAIChatCompletionMessage{
				Role:    "assistant",
				Content: content,
			},
			FinishReason: "stop",
		},
	}
	resp.Body.Usage = OpenAIUsage{}
	return resp, nil
}

func (s *Server) waitForOpenAICompletion(ctx context.Context) error {
	return util.WaitFor(ctx, util.WaitTimeout{
		Timeout:     openAIChatCompletionTimeout,
		MinInterval: 100 * time.Millisecond,
		MaxInterval: 1 * time.Second,
		Clock:       s.clock,
	}, func() (bool, error) {
		return s.conversation.Status() == st.ConversationStatusStable, nil
	})
}

func (s *Server) openAIModelID() string {
	if s.agentType == "" {
		return "agentapi"
	}
	return string(s.agentType)
}

func renderOpenAIChatPrompt(messages []OpenAIChatMessage) (string, error) {
	if len(messages) == 0 {
		return "", fmt.Errorf("messages must contain at least one message")
	}

	if len(messages) == 1 && strings.EqualFold(messages[0].Role, "user") {
		content, err := renderOpenAIMessageContent(messages[0].Content)
		if err != nil {
			return "", err
		}
		content = strings.TrimSpace(content)
		if content == "" {
			return "", fmt.Errorf("message content must not be empty")
		}
		return content, nil
	}

	sections := make([]string, 0, len(messages))
	for _, msg := range messages {
		content, err := renderOpenAIMessageContent(msg.Content)
		if err != nil {
			return "", err
		}
		content = strings.TrimSpace(content)
		if content == "" {
			continue
		}
		label := openAIMessageRoleLabel(msg.Role)
		if msg.Name != "" {
			label = fmt.Sprintf("%s (%s)", label, msg.Name)
		}
		sections = append(sections, fmt.Sprintf("%s:\n%s", label, content))
	}

	prompt := strings.TrimSpace(strings.Join(sections, "\n\n"))
	if prompt == "" {
		return "", fmt.Errorf("message content must not be empty")
	}
	return prompt, nil
}

func renderOpenAIMessageContent(raw json.RawMessage) (string, error) {
	raw = json.RawMessage(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text, nil
	}

	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		textParts := make([]string, 0, len(parts))
		for _, part := range parts {
			if part.Text == "" {
				continue
			}
			switch part.Type {
			case "", "text", "input_text":
				textParts = append(textParts, part.Text)
			}
		}
		return strings.Join(textParts, "\n"), nil
	}

	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("message content must be valid JSON")
	}
	fallback, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("message content could not be rendered")
	}
	return string(fallback), nil
}

func openAIMessageRoleLabel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "system":
		return "System"
	case "developer":
		return "Developer"
	case "assistant":
		return "Assistant"
	case "tool":
		return "Tool"
	case "user", "":
		return "User"
	default:
		return strings.Title(role)
	}
}

func latestAgentMessageAfter(messages []st.ConversationMessage, startIndex int) (st.ConversationMessage, bool) {
	for i := len(messages) - 1; i >= startIndex && i >= 0; i-- {
		if messages[i].Role == st.ConversationRoleAgent && strings.TrimSpace(messages[i].Message) != "" {
			return messages[i], true
		}
	}
	return st.ConversationMessage{}, false
}

func cleanOpenAIResponseContent(content string) string {
	lines := strings.Split(content, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if isOpenAICompatibilityStatusLine(trimmed) {
			continue
		}
		cleaned = append(cleaned, strings.TrimRight(line, " \t"))
	}

	result := strings.TrimSpace(strings.Join(cleaned, "\n"))
	result = strings.TrimPrefix(result, "• ")
	return strings.TrimSpace(result)
}

func isOpenAICompatibilityStatusLine(line string) bool {
	if line == "" {
		return false
	}
	return strings.Contains(line, " · ") &&
		(strings.Contains(line, "gpt-") || strings.Contains(line, "codex")) &&
		(strings.Contains(line, "/") || strings.Contains(line, "~"))
}
