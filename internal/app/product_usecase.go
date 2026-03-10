package app

import (
	"context"
	"fmt"
	"strings"

	"k_ai-one/internal/domain"
	"k_ai-one/internal/logger"
)

// AddProductsResult содержит статистику добавления товаров
type AddProductsResult struct {
	ProductsCreated int
	ProductsUpdated int
	FailedProducts  int
	FailedDetails    []string // Детали ошибок для неудачных товаров
}

// AddProductsUseCase добавляет товары в каталог (строит эмбеддинг по name+description и сохраняет).
type AddProductsUseCase struct {
	Repo     ProductRepository
	Embedder Embedder
}

// AddProducts сохраняет список товаров с оптимизацией:
// - Группирует товары по уникальным product_id или именам
// - Проверяет существование товаров в БД
// - Генерирует embedding батчами (до 2048 за раз) только для новых товаров
// - Создаёт/обновляет товары в products
// Возвращает ошибку и статистику добавления
func (u *AddProductsUseCase) AddProducts(ctx context.Context, products []*domain.ProductInput) (*AddProductsResult, error) {
	result := &AddProductsResult{
		FailedDetails: make([]string, 0),
	}

	if len(products) == 0 {
		return result, nil
	}

	logger.Printf("[AddProducts] Начало обработки %d товаров", len(products))

	// Шаг 1: Нормализуем и группируем товары по уникальным ключам (product_id или name)
	productMap := make(map[string]*domain.ProductInput) // key -> product
	keys := make([]string, 0)

	for _, p := range products {
		// Нормализуем поля
		p.Name = strings.TrimSpace(p.Name)
		p.ProductID = strings.TrimSpace(p.ProductID)
		p.Description = strings.TrimSpace(p.Description)

		if p.Name == "" {
			result.FailedProducts++
			result.FailedDetails = append(result.FailedDetails, "Товар без имени пропущен")
			continue
		}

		// Используем product_id как ключ, если есть, иначе name
		key := p.ProductID
		if key == "" {
			key = p.Name
		}

		// Если товар с таким ключом уже есть, обновляем (берем последний)
		if existing, exists := productMap[key]; exists {
			// Обновляем только если новые данные более полные
			if p.Description != "" && existing.Description == "" {
				existing.Description = p.Description
			}
			if p.Qwt > existing.Qwt {
				existing.Qwt = p.Qwt
			}
			if p.Price > 0 && existing.Price == 0 {
				existing.Price = p.Price
			}
		} else {
			productMap[key] = p
			keys = append(keys, key)
		}
	}

	logger.Printf("[AddProducts] После группировки: %d уникальных товаров", len(productMap))

	// Шаг 2: Проверяем, какие товары уже существуют в БД
	productIDs := make([]string, 0)
	names := make([]string, 0)
	for _, p := range productMap {
		if p.ProductID != "" {
			productIDs = append(productIDs, p.ProductID)
		} else {
			names = append(names, p.Name)
		}
	}

	existingProducts, err := u.Repo.CheckProductsExist(ctx, productIDs, names)
	if err != nil {
		logger.Printf("[AddProducts] ОШИБКА проверки существования товаров: %v", err)
		return result, fmt.Errorf("check products exist: %w", err)
	}

	newProductsCount := 0
	for _, p := range productMap {
		checkKey := p.ProductID
		if checkKey == "" {
			checkKey = p.Name
		}
		if !existingProducts[checkKey] {
			newProductsCount++
		}
	}
	logger.Printf("[AddProducts] Найдено новых товаров: %d, существующих: %d", newProductsCount, len(productMap)-newProductsCount)

	// Шаг 3: Определяем, для каких товаров нужно генерировать embedding
	newProductsForEmbedding := make([]string, 0)
	productsToEmbed := make(map[string]*domain.ProductInput)

	for _, p := range productMap {
		checkKey := p.ProductID
		if checkKey == "" {
			checkKey = p.Name
		}
		if !existingProducts[checkKey] {
			// Для новых товаров создаем текст для embedding (name + description)
			textForEmbedding := p.Name
			if p.Description != "" {
				textForEmbedding += " " + p.Description
			}
			newProductsForEmbedding = append(newProductsForEmbedding, textForEmbedding)
			productsToEmbed[textForEmbedding] = p
		}
	}

	// Шаг 4: Генерируем embedding батчами только для новых товаров
	embeddings := make(map[string][]float32)
	if len(newProductsForEmbedding) > 0 {
		logger.Printf("[AddProducts] Генерация embeddings для %d новых товаров", len(newProductsForEmbedding))
		embeddings, err = u.Embedder.EmbedBatch(ctx, newProductsForEmbedding)
		if err != nil {
			logger.Printf("[AddProducts] ОШИБКА генерации embeddings: %v", err)
			return result, fmt.Errorf("embed batch: %w", err)
		}
		logger.Printf("[AddProducts] Embeddings успешно сгенерированы для %d товаров", len(embeddings))
	}

	// Шаг 5: Подготавливаем данные для сохранения
	productsToSave := make(map[string]*domain.Product)
	embeddingsToSave := make(map[string][]float32)

	// Для новых товаров
	for textForEmbedding, p := range productsToEmbed {
		emb, ok := embeddings[textForEmbedding]
		if !ok {
			result.FailedProducts++
			result.FailedDetails = append(result.FailedDetails, fmt.Sprintf("Embedding не найден для товара %s", p.Name))
			continue
		}

		key := p.ProductID
		if key == "" {
			key = p.Name
		}

		productsToSave[key] = &domain.Product{
			ProductID:   p.ProductID,
			Name:        p.Name,
			Description: p.Description,
			Qwt:         p.Qwt,
			Price:       p.Price,
		}
		embeddingsToSave[key] = emb
	}

	// Шаг 6: Сохраняем новые товары батчем
	if len(productsToSave) > 0 {
		logger.Printf("[AddProducts] Сохранение %d новых товаров в БД", len(productsToSave))
		savedIDs, err := u.Repo.BatchSaveProducts(ctx, productsToSave, embeddingsToSave)
		if err != nil {
			logger.Printf("[AddProducts] ОШИБКА сохранения товаров: %v", err)
			return result, fmt.Errorf("batch save products: %w", err)
		}
		result.ProductsCreated = len(savedIDs)
		logger.Printf("[AddProducts] Успешно сохранено %d новых товаров", len(savedIDs))
	}

	// Шаг 7: Обновляем существующие товары (qwt, price, description)
	existingToUpdate := make(map[string]*domain.ProductInput)
	for _, p := range productMap {
		checkKey := p.ProductID
		if checkKey == "" {
			checkKey = p.Name
		}
		if existingProducts[checkKey] {
			existingToUpdate[checkKey] = p
		}
	}

	if len(existingToUpdate) > 0 {
		logger.Printf("[AddProducts] Обновление %d существующих товаров", len(existingToUpdate))
		// Получаем ID существующих товаров
		existingIDs, err := u.Repo.BatchGetProductIDs(ctx, productIDs, names)
		if err != nil {
			logger.Printf("[AddProducts] ОШИБКА получения ID существующих товаров: %v", err)
			return result, fmt.Errorf("batch get product ids: %w", err)
		}

		// Обновляем каждый товар
		for checkKey, p := range existingToUpdate {
			productID, ok := existingIDs[checkKey]
			if !ok {
				result.FailedProducts++
				result.FailedDetails = append(result.FailedDetails, fmt.Sprintf("ID не найден для товара %s", p.Name))
				continue
			}

			// Получаем текущий товар
			currentProduct, err := u.Repo.GetProductByID(ctx, productID)
			if err != nil {
				result.FailedProducts++
				result.FailedDetails = append(result.FailedDetails, fmt.Sprintf("Ошибка получения товара %s: %v", p.Name, err))
				continue
			}

			// Обновляем поля
			updatedProduct := *currentProduct
			if p.Description != "" {
				updatedProduct.Description = p.Description
			}
			if p.Qwt > 0 {
				updatedProduct.Qwt = p.Qwt
			}
			if p.Price > 0 {
				updatedProduct.Price = p.Price
			}

			// Сохраняем обновленный товар (без нового embedding, используем старый)
			// Для обновления embedding нужно было бы генерировать его заново
			// Пока просто обновляем данные без embedding
			_, err = u.Repo.SaveProduct(ctx, &updatedProduct, nil) // nil embedding - не обновляем
			if err != nil {
				result.FailedProducts++
				result.FailedDetails = append(result.FailedDetails, fmt.Sprintf("Ошибка обновления товара %s: %v", p.Name, err))
				continue
			}
			result.ProductsUpdated++
		}
		logger.Printf("[AddProducts] Успешно обновлено %d товаров", result.ProductsUpdated)
	}

	logger.Printf("[AddProducts] Завершено. Создано: %d, Обновлено: %d, Ошибок: %d",
		result.ProductsCreated, result.ProductsUpdated, result.FailedProducts)

	return result, nil
}
