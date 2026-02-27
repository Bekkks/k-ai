package app

import (
	"context"
	"encoding/json"
)

const searchProductsToolName = "search_products"

// ChatUseCase — диалог с ассистентом по каталогу (использует ChatGateway и tool search_products).
type ChatUseCase struct {
	ChatGateway ChatGateway
	Embedder    Embedder
	ProductRepo ProductRepository
}

// Chat возвращает ответ ассистента на сообщение пользователя.
func (u *ChatUseCase) Chat(ctx context.Context, userMessage string) (string, error) {
	tools := []ToolDef{
		{
			Name:        searchProductsToolName,
			Description: "Поиск товаров по названию или описанию. Вызывай при запросе пользователя о товарах.",
			ParamsJSON:  `{"type":"object","properties":{"query":{"type":"string","description":"Поисковый запрос: название или описание товара"}},"required":["query"]}`,
		},
	}
	systemPrompt := "Ты помощник по каталогу товаров. Когда пользователь спрашивает о товарах, вызывай инструмент search_products с подходящим запросом и на основе результатов отвечай кратко и по делу."

	runTool := func(ctx context.Context, name, args string) (string, error) {
		if name != searchProductsToolName {
			return "", nil
		}
		var parsed struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal([]byte(args), &parsed)
		return u.runSearchProducts(ctx, parsed.Query), nil
	}

	return u.ChatGateway.Chat(ctx, systemPrompt, userMessage, tools, runTool)
}

func (u *ChatUseCase) runSearchProducts(ctx context.Context, query string) string {
	emb, err := u.Embedder.Embed(ctx, query)
	if err != nil {
		return "Ошибка поиска: " + err.Error()
	}
	products, err := u.ProductRepo.SearchByVector(ctx, emb, 5)
	if err != nil {
		return "Ошибка поиска: " + err.Error()
	}
	if len(products) == 0 {
		return "Товары не найдены."
	}
	b, _ := json.MarshalIndent(products, "", "  ")
	return string(b)
}
