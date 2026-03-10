package openai

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/sashabaranov/go-openai"
	"github.com/sashabaranov/go-openai/jsonschema"

	"k_ai-one/internal/app"
)

// ChatGateway реализует app.ChatGateway через OpenAI Chat Completions с tool calls.
type ChatGateway struct {
	client *openai.Client
	model  string
}

// NewChatGateway создаёт шлюз чата с опциональным прокси через SSH-туннель.
func NewChatGateway(apiKey, model string) *ChatGateway {
	var httpClient *http.Client
	
	// Проверяем, нужно ли использовать прокси (через переменную окружения)
	proxyURL := getEnv("OPENAI_PROXY", "")
	if proxyURL != "" {
		proxyUrl, err := url.Parse(proxyURL)
		if err == nil {
			transport := &http.Transport{
				Proxy: http.ProxyURL(proxyUrl),
			}
			httpClient = &http.Client{
				Transport: transport,
				Timeout:   time.Minute * 2,
			}
		}
	}
	
	// Если прокси не настроен, используем клиент без прокси
	if httpClient == nil {
		transport := &http.Transport{
			Proxy: nil, // Явно отключаем прокси
		}
		httpClient = &http.Client{
			Transport: transport,
			Timeout:   time.Minute * 2,
		}
	}

	// Создание конфига с кастомным HTTP-клиентом
	config := openai.DefaultConfig(apiKey)
	config.HTTPClient = httpClient

	return &ChatGateway{
		client: openai.NewClientWithConfig(config),
		model:  model,
	}
}

// getEnv получает переменную окружения или возвращает defaultValue
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Chat выполняет диалог с поддержкой tool calls; runTool вызывается при каждом tool call.
// Принимает массив сообщений с историей диалога.
// saveMessage вызывается только для сохранения финальных ответов assistant (без tool calls и tool results).
func (g *ChatGateway) Chat(ctx context.Context, messages []app.ChatMessage, tools []app.ToolDef, runTool app.ToolRunner, saveMessage func(role, content, toolCallID, toolName string)) (string, error) {
	openaiTools := makeOpenAITools(tools)
	
	// Конвертируем app.ChatMessage в openai.ChatCompletionMessage
	// В истории не должно быть tool messages (мы их не сохраняем)
	openaiMessages := make([]openai.ChatCompletionMessage, 0, len(messages))
	for _, msg := range messages {
		// Пропускаем tool messages при загрузке истории (их не должно быть)
		if msg.Role == openai.ChatMessageRoleTool {
			continue
		}
		openaiMsg := openai.ChatCompletionMessage{
			Role:    msg.Role,
			Content: msg.Content,
		}
		openaiMessages = append(openaiMessages, openaiMsg)
	}

	for {
		resp, err := g.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
			Model:    g.model,
			Messages: openaiMessages,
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
			// Не сохраняем assistant с tool calls - сохраняем только финальные ответы
			for _, tc := range msg.ToolCalls {
				result, err := runTool(ctx, tc.Function.Name, tc.Function.Arguments)
				if err != nil {
					result = "Ошибка: " + err.Error()
				}
				// Важно: в go-openai нужно добавлять сообщение с ToolCalls перед результатом
				openaiMessages = append(openaiMessages, msg)
				toolMsg := openai.ChatCompletionMessage{
					Role:       openai.ChatMessageRoleTool,
					Content:    result,
					ToolCallID: tc.ID,
					Name:       tc.Function.Name,
				}
				openaiMessages = append(openaiMessages, toolMsg)
				
				// НЕ сохраняем tool messages в БД - сохраняем только финальные ответы assistant
			}
			continue
		}
		
		// Сохраняем только финальный ответ assistant (без tool calls)
		if saveMessage != nil {
			saveMessage(openai.ChatMessageRoleAssistant, msg.Content, "", "")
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
