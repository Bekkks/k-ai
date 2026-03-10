package app

import (
	"context"

	"k_ai-one/internal/domain"
)

// ProductRepository — порт хранилища товаров (векторный поиск и сохранение).
type ProductRepository interface {
	// Сохранение товара с эмбеддингом
	SaveProduct(ctx context.Context, product *domain.Product, embedding []float32) (int, error)
	
	// Поиск товаров по вектору (возвращает полную информацию с qwt и price)
	SearchProductsByVector(ctx context.Context, embedding []float32, limit int) ([]*domain.Product, error)
	
	// Поиск товаров по тексту (ILIKE поиск по name и description)
	SearchProductsByText(ctx context.Context, query string, limit int) ([]*domain.Product, error)
	
	// Проверить существование товаров по product_id или именам (возвращает map[product_id]exists или map[name]exists)
	CheckProductsExist(ctx context.Context, productIDs []string, names []string) (map[string]bool, error)
	
	// Получить товар по ID
	GetProductByID(ctx context.Context, productID int) (*domain.Product, error)
	
	// Получить товар по имени
	GetProductByName(ctx context.Context, name string) (*domain.Product, error)
	
	// BatchSaveProducts сохраняет несколько товаров батчем (быстрее чем по одному)
	// Возвращает map[product_id]productID или map[name]productID
	BatchSaveProducts(ctx context.Context, products map[string]*domain.Product, embeddings map[string][]float32) (map[string]int, error)
	
	// BatchGetProductIDs получает ID товаров по product_id или именам батчем
	// Возвращает map[product_id]productID или map[name]productID (только для существующих)
	BatchGetProductIDs(ctx context.Context, productIDs []string, names []string) (map[string]int, error)
	
	// CheckProductAvailability проверяет наличие товара (qwt >= quantity)
	CheckProductAvailability(ctx context.Context, productID int, quantity int) (bool, error)
	
	// DecreaseProductQuantity уменьшает количество товара (qwt -= quantity)
	DecreaseProductQuantity(ctx context.Context, productID int, quantity int) error
}

// Embedder — порт сервиса эмбеддингов.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	// EmbedBatch возвращает векторы для списка текстов (batch API, до 2048 текстов за раз).
	// Возвращает map[text]embedding для соответствия текста и его вектора.
	EmbedBatch(ctx context.Context, texts []string) (map[string][]float32, error)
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
	Chat(ctx context.Context, messages []ChatMessage, tools []ToolDef, runTool ToolRunner, saveMessage func(role, content, toolCallID, toolName string)) (reply string, err error)
}

// ChatMessage — сообщение для LLM (упрощенная версия для порта).
type ChatMessage struct {
	Role       string
	Content    string
	ToolCallID string
	ToolName   string
}

// ChatRepository — порт хранилища истории диалогов.
type ChatRepository interface {
	CreateThread(ctx context.Context, threadID string) error
	GetThreadMessages(ctx context.Context, threadID string) ([]*domain.ChatMessage, error)
	SaveMessage(ctx context.Context, msg *domain.ChatMessage) error
	CleanupOldThreads(ctx context.Context) (int, error)
}

// OrderRepository — порт хранилища заказов.
type OrderRepository interface {
	CreateOrder(ctx context.Context, order *domain.OrderInput) (int, error)
}
