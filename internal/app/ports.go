package app

import (
	"context"

	"k_ai-one/internal/domain"
)

// ProductRepository — порт хранилища товаров и аптек (векторный поиск и сохранение).
type ProductRepository interface {
	// Сохранение товара с эмбеддингом
	SaveProduct(ctx context.Context, name string, embedding []float32) (int, error)
	
	// Поиск товаров по вектору
	SearchProductsByVector(ctx context.Context, embedding []float32, limit int) ([]*domain.Product, error)
	
	// Получить или создать аптеку
	// Возвращает (pharmacyID, created, error) где created=true если аптека была создана, false если обновлена
	GetOrCreatePharmacy(ctx context.Context, address, phone string) (int, bool, error)
	
	// Сохранить связь товара с аптекой (цена и количество)
	SavePharmacyProduct(ctx context.Context, productID, pharmacyID int, price int, qwt int) error
	
	// Найти аптеки с товаром в наличии (qwt > 0)
	FindPharmaciesWithProduct(ctx context.Context, productID int) ([]*domain.PharmacyWithProduct, error)
	
	// Обновить номера телефонов аптек по адресам
	UpdatePharmacyPhones(ctx context.Context, phones map[string]string) error
	
	// Проверить существование товаров по именам (возвращает map[name]exists)
	CheckProductsExist(ctx context.Context, names []string) (map[string]bool, error)
	
	// Получить ID товара по имени (если существует)
	GetProductIDByName(ctx context.Context, name string) (int, error)
	
	// BatchSaveProducts сохраняет несколько товаров батчем (быстрее чем по одному)
	// Возвращает map[name]productID
	BatchSaveProducts(ctx context.Context, products map[string][]float32) (map[string]int, error)
	
	// BatchGetProductIDs получает ID товаров по именам батчем
	// Возвращает map[name]productID (только для существующих)
	BatchGetProductIDs(ctx context.Context, names []string) (map[string]int, error)
	
	// DecreaseProductQuantity уменьшает количество товара в аптеке
	DecreaseProductQuantity(ctx context.Context, productID, pharmacyID, quantity int) error
	
	// GetPharmacyIDByAddress возвращает ID аптеки по адресу
	GetPharmacyIDByAddress(ctx context.Context, address string) (int, error)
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
