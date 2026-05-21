package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/agentapi/lib/logctx"
	"github.com/coder/agentapi/lib/msgfmt"
	st "github.com/coder/agentapi/lib/screentracker"
	"github.com/stretchr/testify/require"
)

type fakeOpenAIConversation struct {
	status   st.ConversationStatus
	messages []st.ConversationMessage
	sent     []string
	response string
	sendErr  error
}

func newFakeOpenAIConversation(response string) *fakeOpenAIConversation {
	return &fakeOpenAIConversation{
		status: st.ConversationStatusStable,
		messages: []st.ConversationMessage{
			{
				Id:      0,
				Role:    st.ConversationRoleAgent,
				Message: "ready",
				Time:    time.Unix(1, 0),
			},
		},
		response: response,
	}
}

func (f *fakeOpenAIConversation) Messages() []st.ConversationMessage {
	messages := make([]st.ConversationMessage, len(f.messages))
	copy(messages, f.messages)
	return messages
}

func (f *fakeOpenAIConversation) Send(parts ...st.MessagePart) error {
	if f.sendErr != nil {
		return f.sendErr
	}

	var prompt strings.Builder
	for _, part := range parts {
		prompt.WriteString(part.String())
	}
	f.sent = append(f.sent, prompt.String())

	now := time.Unix(2, 0)
	f.messages = append(f.messages, st.ConversationMessage{
		Id:      len(f.messages),
		Role:    st.ConversationRoleUser,
		Message: prompt.String(),
		Time:    now,
	})
	f.messages = append(f.messages, st.ConversationMessage{
		Id:      len(f.messages),
		Role:    st.ConversationRoleAgent,
		Message: f.response,
		Time:    now.Add(time.Second),
	})
	f.status = st.ConversationStatusStable
	return nil
}

func (f *fakeOpenAIConversation) Start(context.Context) {}

func (f *fakeOpenAIConversation) Status() st.ConversationStatus {
	return f.status
}

func (f *fakeOpenAIConversation) Text() string {
	return ""
}

func (f *fakeOpenAIConversation) SaveState() error {
	return nil
}

func newOpenAITestServer(t *testing.T, conversation st.Conversation) *httptest.Server {
	t.Helper()

	ctx := logctx.WithLogger(context.Background(), slog.New(slog.NewTextHandler(os.Stdout, nil)))
	srv, err := NewServer(ctx, ServerConfig{
		AgentType:      msgfmt.AgentTypeCodex,
		AgentIO:        nil,
		Port:           0,
		ChatBasePath:   "/chat",
		AllowedHosts:   []string{"*"},
		AllowedOrigins: []string{"*"},
	})
	require.NoError(t, err)
	if conversation != nil {
		srv.conversation = conversation
	}
	tsServer := httptest.NewServer(srv.Handler())
	t.Cleanup(tsServer.Close)
	return tsServer
}

func TestOpenAIModelsEndpoint(t *testing.T) {
	t.Parallel()

	tsServer := newOpenAITestServer(t, nil)

	resp, err := tsServer.Client().Get(tsServer.URL + "/v1/models")
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body struct {
		Object string `json:"object"`
		Data   []struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.Equal(t, "list", body.Object)
	require.Len(t, body.Data, 1)
	require.Equal(t, "codex", body.Data[0].ID)
	require.Equal(t, "model", body.Data[0].Object)
	require.Equal(t, "agentapi", body.Data[0].OwnedBy)
}

func TestOpenAIChatCompletionsEndpoint(t *testing.T) {
	t.Parallel()

	conversation := newFakeOpenAIConversation("• 你好，我在这里。\n\n  gpt-5.5 xhigh · ~/projects/agentapi")
	tsServer := newOpenAITestServer(t, conversation)

	payload := []byte(`{"model":"codex","messages":[{"role":"user","content":"你好，用一句话回复我。"}]}`)
	resp, err := tsServer.Client().Post(tsServer.URL+"/v1/chat/completions", "application/json", bytes.NewReader(payload))
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, []string{"你好，用一句话回复我。"}, conversation.sent)

	var body struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		Model   string `json:"model"`
		Choices []struct {
			Index   int `json:"index"`
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.NotEmpty(t, body.ID)
	require.Equal(t, "chat.completion", body.Object)
	require.NotZero(t, body.Created)
	require.Equal(t, "codex", body.Model)
	require.Len(t, body.Choices, 1)
	require.Equal(t, 0, body.Choices[0].Index)
	require.Equal(t, "assistant", body.Choices[0].Message.Role)
	require.Equal(t, "你好，我在这里。", body.Choices[0].Message.Content)
	require.Equal(t, "stop", body.Choices[0].FinishReason)
	require.Equal(t, 0, body.Usage.TotalTokens)
}

func TestOpenAIChatCompletionsRejectsStreaming(t *testing.T) {
	t.Parallel()

	conversation := newFakeOpenAIConversation("unused")
	tsServer := newOpenAITestServer(t, conversation)

	payload := []byte(`{"model":"codex","stream":true,"messages":[{"role":"user","content":"hello"}]}`)
	resp, err := tsServer.Client().Post(tsServer.URL+"/v1/chat/completions", "application/json", bytes.NewReader(payload))
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.Empty(t, conversation.sent)
}

func TestOpenAIChatCompletionsIgnoresUnsupportedOpenAIFields(t *testing.T) {
	t.Parallel()

	conversation := newFakeOpenAIConversation("done")
	tsServer := newOpenAITestServer(t, conversation)

	payload := []byte(`{
		"model": "codex",
		"messages": [
			{
				"role": "assistant",
				"content": "Previous answer.",
				"tool_calls": [{"id":"call_1","type":"function","function":{"name":"noop","arguments":"{}"}}]
			},
			{
				"role": "tool",
				"tool_call_id": "call_1",
				"content": "tool result"
			},
			{
				"role": "user",
				"content": "continue"
			}
		],
		"tools": [{"type":"function","function":{"name":"noop","description":"noop","parameters":{"type":"object","properties":{}}}}],
		"tool_choice": "auto",
		"parallel_tool_calls": true,
		"extra_body": {"reasoning_effort":"medium"}
	}`)
	resp, err := tsServer.Client().Post(tsServer.URL+"/v1/chat/completions", "application/json", bytes.NewReader(payload))
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, conversation.sent, 1)
	require.Contains(t, conversation.sent[0], "Assistant:\nPrevious answer.")
	require.Contains(t, conversation.sent[0], "Tool:\ntool result")
	require.Contains(t, conversation.sent[0], "User:\ncontinue")
}

func TestRenderOpenAIChatPrompt(t *testing.T) {
	t.Parallel()

	prompt, err := renderOpenAIChatPrompt([]OpenAIChatMessage{
		{
			Role:    "system",
			Content: json.RawMessage(`"Be concise."`),
		},
		{
			Role:    "user",
			Name:    "alice",
			Content: json.RawMessage(`[{"type":"text","text":"Hello"},{"type":"input_text","text":"World"}]`),
		},
		{
			Role:    "assistant",
			Content: json.RawMessage(`"Hi."`),
		},
	})
	require.NoError(t, err)
	require.Equal(t, "System:\nBe concise.\n\nUser (alice):\nHello\nWorld\n\nAssistant:\nHi.", prompt)
}
