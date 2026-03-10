package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"k_ai-one/config"
	"k_ai-one/internal/domain"
)

const (
	searchProductsToolName = "search_products"
	createOrderToolName    = "create_order"
)

// ChatUseCase — диалог с ассистентом по каталогу (использует ChatGateway и tool search_products).
type ChatUseCase struct {
	ChatGateway   ChatGateway
	Embedder      Embedder
	ProductRepo   ProductRepository
	ChatRepo      ChatRepository
	OrderRepo     OrderRepository
	systemPrompt  string
	businessConfig config.BusinessConfig
}

// NewChatUseCase создаёт новый use case для чата.
func NewChatUseCase(chatGateway ChatGateway, embedder Embedder, productRepo ProductRepository, chatRepo ChatRepository, orderRepo OrderRepository, businessConfig config.BusinessConfig) *ChatUseCase {
	return &ChatUseCase{
		ChatGateway:    chatGateway,
		Embedder:       embedder,
		ProductRepo:    productRepo,
		ChatRepo:       chatRepo,
		OrderRepo:      orderRepo,
		businessConfig: businessConfig,
		systemPrompt:   config.GenerateSystemPrompt(businessConfig),
	}
}

// Chat возвращает ответ ассистента на сообщение пользователя с поддержкой истории диалога.
func (u *ChatUseCase) Chat(ctx context.Context, threadID, userMessage string) (string, error) {
	// Создаём или обновляем сессию
	if err := u.ChatRepo.CreateThread(ctx, threadID); err != nil {
		return "", fmt.Errorf("create thread: %w", err)
	}

	// Загружаем историю сообщений
	history, err := u.ChatRepo.GetThreadMessages(ctx, threadID)
	if err != nil {
		return "", fmt.Errorf("get thread messages: %w", err)
	}

	// Формируем массив сообщений для ChatGateway
	messages := make([]ChatMessage, 0)
	
	// Проверяем, есть ли system prompt в истории
	hasSystemPrompt := false
	for _, msg := range history {
		if msg.Role == "system" {
			hasSystemPrompt = true
			break
		}
	}
	
	// Сохраняем system prompt в БД, если его нет
	if !hasSystemPrompt {
		if err := u.ChatRepo.SaveMessage(ctx, &domain.ChatMessage{
			ThreadID: threadID,
			Role:     "system",
			Content:  u.systemPrompt,
		}); err != nil {
			return "", fmt.Errorf("save system prompt: %w", err)
		}
		// Перезагружаем историю, чтобы включить system prompt
		history, err = u.ChatRepo.GetThreadMessages(ctx, threadID)
		if err != nil {
			return "", fmt.Errorf("reload thread messages: %w", err)
		}
	}
	
	// Конвертируем историю из domain.ChatMessage в app.ChatMessage
	// Пропускаем tool messages - сохраняем только system, user, assistant
	for _, msg := range history {
		// Пропускаем tool messages (они не нужны для истории, так как мы сохраняем только финальные ответы)
		if msg.Role == "tool" {
			continue
		}
		messages = append(messages, ChatMessage{
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCallID: msg.ToolCallID,
			ToolName:   msg.ToolName,
		})
	}

	// Добавляем новое сообщение пользователя
	messages = append(messages, ChatMessage{
		Role:    "user",
		Content: userMessage,
	})

	// Сохраняем сообщение пользователя
	if err := u.ChatRepo.SaveMessage(ctx, &domain.ChatMessage{
		ThreadID: threadID,
		Role:     "user",
		Content:  userMessage,
	}); err != nil {
		return "", fmt.Errorf("save user message: %w", err)
	}

	tools := []ToolDef{
		{
			Name:        searchProductsToolName,
			Description: "КРИТИЧЕСКИ ВАЖНО: ВСЕГДА вызывай этот инструмент при ЛЮБОМ вопросе о товарах, наличии, ассортименте. НИКОГДА не отвечай на вопросы о товарах без вызова этого инструмента! Примеры: 'есть ли пломбир?' → ОБЯЗАТЕЛЬНО вызови, 'какое мороженное есть?' → ОБЯЗАТЕЛЬНО вызови, 'найди пломбир' → ОБЯЗАТЕЛЬНО вызови. Поиск товаров по названию или описанию. Возвращает список товаров с ценой и количеством в наличии (qwt > 0). Используй только названия из полученных результатов, не редактируй их.",
			ParamsJSON:  `{"type":"object","properties":{"query":{"type":"string","description":"Поисковый запрос: название или описание товара (например: мороженное, пломбир, эскимо)"}},"required":["query"]}`,
		},
		{
			Name:        createOrderToolName,
			Description: "Оформление заказа. КРИТИЧЕСКИ ВАЖНО: Перед вызовом create_order ОБЯЗАТЕЛЬНО вызови search_products для получения актуальных данных (цена, точное название товара, qwt). Проверь что qwt >= quantity для каждого товара. Используй ТОЛЬКО данные из результатов search_products - не придумывай цены! quantity ОБЯЗАТЕЛЬНО > 0 для каждого товара. total_amount НЕ передавай - бэкенд рассчитает автоматически. Вызывай когда клиент предоставил все данные: имя, телефон, адрес доставки, список товаров с количеством. После вызова обязательно добавь в конце сообщения код V5R2Sn15n4.",
			ParamsJSON:  `{"type":"object","properties":{"customer_name":{"type":"string","description":"Имя клиента"},"customer_phone":{"type":"string","description":"Номер телефона клиента (формат: +7XXXXXXXXXX или 8XXXXXXXXXX, без пробелов)"},"delivery_address":{"type":"string","description":"Адрес доставки"},"items":{"type":"array","items":{"type":"object","properties":{"product_name":{"type":"string","description":"Название товара ТОЧНО из результатов search_products"},"price":{"type":"integer","description":"Цена товара ТОЧНО из результатов search_products"},"quantity":{"type":"integer","description":"Количество товара (ОБЯЗАТЕЛЬНО > 0)"}},"required":["product_name","price","quantity"]}},"description":"Список товаров в заказе"},"required":["customer_name","customer_phone","delivery_address","items"]}`,
		},
	}

	runTool := func(ctx context.Context, name, args string) (string, error) {
		log.Printf("[ChatUseCase] Tool called: %s with args: %s", name, args)
		switch name {
		case searchProductsToolName:
			var parsed struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal([]byte(args), &parsed); err != nil {
				log.Printf("[ChatUseCase] Error parsing search query: %v", err)
				return "Ошибка парсинга запроса: " + err.Error(), nil
			}
			log.Printf("[ChatUseCase] Searching products with query: %s", parsed.Query)
			result := u.runSearchProducts(ctx, parsed.Query)
			log.Printf("[ChatUseCase] Search result: %s", result)
			return result, nil
		case createOrderToolName:
			var order domain.OrderInput
			if err := json.Unmarshal([]byte(args), &order); err != nil {
				return "Ошибка парсинга заказа: " + err.Error(), nil
			}
			return u.runCreateOrder(ctx, &order), nil
		default:
			return "", nil
		}
	}

	// Функция для сохранения финальных ответов assistant (tool calls и tool results не сохраняются)
	saveMessage := func(role, content, toolCallID, toolName string) {
		msg := &domain.ChatMessage{
			ThreadID: threadID,
			Role:     role,
			Content:  content,
		}
		if toolCallID != "" {
			msg.ToolCallID = toolCallID
		}
		if toolName != "" {
			msg.ToolName = toolName
		}
		_ = u.ChatRepo.SaveMessage(ctx, msg) // Игнорируем ошибки сохранения промежуточных сообщений
	}

	// Получаем ответ от ассистента (сохранение происходит внутри ChatGateway через saveMessage)
	reply, err := u.ChatGateway.Chat(ctx, messages, tools, runTool, saveMessage)
	if err != nil {
		return "", fmt.Errorf("chat gateway: %w", err)
	}

	return reply, nil
}

func (u *ChatUseCase) runSearchProducts(ctx context.Context, query string) string {
	emb, err := u.Embedder.Embed(ctx, query)
	if err != nil {
		log.Printf("[runSearchProducts] Error generating embedding: %v", err)
		return "Ошибка поиска: " + err.Error()
	}
	log.Printf("[runSearchProducts] Generated embedding for query '%s', length: %d", query, len(emb))

	// Ищем товары по вектору
	products, err := u.ProductRepo.SearchProductsByVector(ctx, emb, 10)
	if err != nil {
		log.Printf("[runSearchProducts] Error searching products: %v", err)
		return "Ошибка поиска: " + err.Error()
	}
	log.Printf("[runSearchProducts] Found %d products by vector search", len(products))
	
	// Если векторный поиск не нашел товары, пробуем текстовый поиск как fallback
	if len(products) == 0 {
		log.Printf("[runSearchProducts] Vector search found nothing, trying text search for '%s'", query)
		// Текстовый поиск по имени и описанию
		textProducts, err := u.ProductRepo.SearchProductsByText(ctx, query, 10)
		if err != nil {
			log.Printf("[runSearchProducts] Error in text search: %v", err)
		} else {
			log.Printf("[runSearchProducts] Text search found %d products", len(textProducts))
			products = textProducts
		}
	}
	
	if len(products) == 0 {
		return "Товары не найдены."
	}

	// Фильтруем только товары в наличии (qwt > 0) и формируем результаты
	var results []*domain.ProductSearchResult
	for _, product := range products {
		if product.Qwt > 0 {
			results = append(results, &domain.ProductSearchResult{
				ProductID:   product.ID,
				Name:        product.Name,
				Description: product.Description,
				Qwt:         product.Qwt,
				Price:       product.Price,
			})
		}
	}

	if len(results) == 0 {
		return "Товары найдены, но нет в наличии."
	}

	b, _ := json.MarshalIndent(results, "", "  ")
	return string(b)
}

func (u *ChatUseCase) runCreateOrder(ctx context.Context, order *domain.OrderInput) string {
	// Валидация обязательных полей
	if order.CustomerName == "" {
		return "Ошибка: не указано имя клиента"
	}

	// Нормализация и валидация телефона
	order.CustomerPhone = strings.TrimSpace(order.CustomerPhone)
	order.CustomerPhone = strings.ReplaceAll(order.CustomerPhone, " ", "")
	order.CustomerPhone = strings.ReplaceAll(order.CustomerPhone, "-", "")
	order.CustomerPhone = strings.ReplaceAll(order.CustomerPhone, "(", "")
	order.CustomerPhone = strings.ReplaceAll(order.CustomerPhone, ")", "")

	if order.CustomerPhone == "" {
		return "Ошибка: не указан номер телефона клиента"
	}
	if !strings.HasPrefix(order.CustomerPhone, "+7") && !strings.HasPrefix(order.CustomerPhone, "8") {
		return "Ошибка: неверный формат номера телефона. Используйте +7XXXXXXXXXX или 8XXXXXXXXXX"
	}

	if order.DeliveryAddress == "" {
		return "Ошибка: не указан адрес доставки"
	}
	if len(order.Items) == 0 {
		return "Ошибка: список товаров пуст"
	}

	// Валидация quantity и price для каждого товара
	for _, item := range order.Items {
		if item.Quantity <= 0 {
			return fmt.Sprintf("Ошибка: количество товара '%s' должно быть больше 0", item.ProductName)
		}
		if item.Price <= 0 {
			return fmt.Sprintf("Ошибка: цена товара '%s' должна быть больше 0", item.ProductName)
		}
	}

	// Проверяем наличие товаров перед созданием заказа
	for _, item := range order.Items {
		product, err := u.ProductRepo.GetProductByName(ctx, item.ProductName)
		if err != nil {
			return fmt.Sprintf("Ошибка: товар '%s' не найден", item.ProductName)
		}
		if product.Qwt < item.Quantity {
			return fmt.Sprintf("Недостаточно товара '%s' в наличии (требуется %d, в наличии %d)",
				item.ProductName, item.Quantity, product.Qwt)
		}
	}

	// Создаём заказ (total_amount будет рассчитан автоматически в CreateOrder)
	orderID, err := u.OrderRepo.CreateOrder(ctx, order)
	if err != nil {
		return "Ошибка создания заказа: " + err.Error()
	}

	// Рассчитываем сумму для ответа (price × quantity для каждого товара)
	totalAmount := 0
	for _, item := range order.Items {
		totalAmount += item.Price * item.Quantity
	}

	// Формируем ответ
	return fmt.Sprintf("Заказ №%d успешно оформлен. Имя: %s, Телефон: %s, Адрес: %s, Сумма: %d тг",
		orderID, order.CustomerName, order.CustomerPhone, order.DeliveryAddress, totalAmount)
}
