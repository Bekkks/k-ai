package openai

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/sashabaranov/go-openai"
)

const embeddingModel = "text-embedding-3-small"

// Embedder реализует app.Embedder через OpenAI Embeddings API.
type Embedder struct {
	client *openai.Client
}

// NewEmbedder создаёт клиента эмбеддингов с опциональным прокси через SSH-туннель.
func NewEmbedder(apiKey string) *Embedder {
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
				Timeout:   time.Minute * 10, // Увеличиваем таймаут для batch запросов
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
			Timeout:   time.Minute * 10,
		}
	}

	// Создание конфига с кастомным HTTP-клиентом
	config := openai.DefaultConfig(apiKey)
	config.HTTPClient = httpClient

	return &Embedder{
		client: openai.NewClientWithConfig(config),
	}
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
		return nil, nil // Возвращаем nil, если данных нет
	}
	return resp.Data[0].Embedding, nil
}

// EmbedBatch возвращает векторы для списка текстов (batch API, до 2048 текстов за раз).
// Возвращает map[text]embedding для соответствия текста и его вектора.
func (e *Embedder) EmbedBatch(ctx context.Context, texts []string) (map[string][]float32, error) {
	if len(texts) == 0 {
		return make(map[string][]float32), nil
	}
	
	// OpenAI поддерживает до 2048 текстов за один запрос
	const maxBatchSize = 2048
	result := make(map[string][]float32)
	
	// Разбиваем на батчи по 2048
	for i := 0; i < len(texts); i += maxBatchSize {
		end := i + maxBatchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := texts[i:end]
		
		resp, err := e.client.CreateEmbeddings(ctx, openai.EmbeddingRequest{
			Model: embeddingModel,
			Input: batch,
		})
		if err != nil {
			return nil, err
		}
		
		// Сопоставляем результаты с исходными текстами
		// OpenAI возвращает результаты в том же порядке, что и входные данные
		for j, data := range resp.Data {
			if j < len(batch) {
				result[batch[j]] = data.Embedding
			}
		}
	}
	
	return result, nil
}
