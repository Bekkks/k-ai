package app

import (
	"context"

	"k_ai-one/internal/domain"
)

// ProductRepository — порт хранилища товаров (векторный поиск и сохранение).
type ProductRepository interface {
	Save(ctx context.Context, p *domain.Product, embedding []float32) error
	SearchByVector(ctx context.Context, embedding []float32, limit int) ([]*domain.Product, error)
}

// Embedder — порт сервиса эмбеддингов.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// ToolDef — описание инструмента для LLM (без привязки к OpenAI).
type ToolDef struct {
	Name        string
	Description string
	ParamsJSON  string
}

// ToolRunner вызывается при tool call от LLM; name + args → результат для ответа модели.
type ToolRunner func(ctx context.Context, name, args string) (result string, err error)

// ChatGateway — порт чата с LLM (с поддержкой tool calls).
type ChatGateway interface {
	Chat(ctx context.Context, systemPrompt, userMessage string, tools []ToolDef, runTool ToolRunner) (reply string, err error)
}
