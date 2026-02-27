package openai

import (
	"context"
	"fmt"

	"github.com/sashabaranov/go-openai"
	"github.com/sashabaranov/go-openai/jsonschema"

	"k_ai-one/internal/app"
)

// ChatGateway реализует app.ChatGateway через OpenAI Chat Completions с tool calls.
type ChatGateway struct {
	client *openai.Client
	model  string
}

// NewChatGateway создаёт шлюз чата (model — например gpt-4o-mini).
func NewChatGateway(apiKey, model string) *ChatGateway {
	return &ChatGateway{
		client: openai.NewClient(apiKey),
		model:  model,
	}
}

// Chat выполняет диалог с поддержкой tool calls; runTool вызывается при каждом tool call.
func (g *ChatGateway) Chat(ctx context.Context, systemPrompt, userMessage string, tools []app.ToolDef, runTool app.ToolRunner) (string, error) {
	openaiTools := makeOpenAITools(tools)
	messages := []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleSystem, Content: systemPrompt},
		{Role: openai.ChatMessageRoleUser, Content: userMessage},
	}

	for {
		resp, err := g.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
			Model:    g.model,
			Messages: messages,
			Tools:    openaiTools,
		})
		if err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("empty choices")
		}
		msg := resp.Choices[0].Message

		if len(msg.ToolCalls) > 0 {
			for _, tc := range msg.ToolCalls {
				result, err := runTool(ctx, tc.Function.Name, tc.Function.Arguments)
				if err != nil {
					result = "Ошибка: " + err.Error()
				}
				messages = append(messages, msg)
				messages = append(messages, openai.ChatCompletionMessage{
					Role:       openai.ChatMessageRoleTool,
					Content:    result,
					ToolCallID: tc.ID,
					Name:       tc.Function.Name,
				})
			}
			continue
		}
		return msg.Content, nil
	}
}

func makeOpenAITools(tools []app.ToolDef) []openai.Tool {
	out := make([]openai.Tool, 0, len(tools))
	for _, t := range tools {
		params := toolParams(t)
		out = append(out, openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			},
		})
	}
	return out
}

func toolParams(t app.ToolDef) jsonschema.Definition {
	if t.Name == "search_products" {
		return jsonschema.Definition{
			Type: jsonschema.Object,
			Properties: map[string]jsonschema.Definition{
				"query": {
					Type:        jsonschema.String,
					Description: "Поисковый запрос: название или описание товара (например: телефон Samsung, ноутбук)",
				},
			},
			Required: []string{"query"},
		}
	}
	return jsonschema.Definition{Type: jsonschema.Object}
}
