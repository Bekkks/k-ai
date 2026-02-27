package openai

import (
	"context"

	"github.com/sashabaranov/go-openai"
)

const embeddingModel = "text-embedding-3-small"

// Embedder реализует app.Embedder через OpenAI Embeddings API.
type Embedder struct {
	client *openai.Client
}

// NewEmbedder создаёт клиента эмбеддингов.
func NewEmbedder(apiKey string) *Embedder {
	return &Embedder{client: openai.NewClient(apiKey)}
}

// Embed возвращает вектор для текста.
func (e *Embedder) Embed(ctx context.Context, text string) ([]float32, error) {
	resp, err := e.client.CreateEmbeddings(ctx, openai.EmbeddingRequest{
		Model: embeddingModel,
		Input: []string{text},
	})
	if err != nil {
		return nil, err
	}
	if len(resp.Data) == 0 {
		return nil, err
	}
	return resp.Data[0].Embedding, nil
}
