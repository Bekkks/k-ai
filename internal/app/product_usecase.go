package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"k_ai-one/internal/domain"
	"k_ai-one/internal/logger"
)

const maxConcurrency = 50 // Увеличено для обработки связей товар-аптека

// AddProductsResult содержит статистику добавления товаров
type AddProductsResult struct {
	ProductsCreated          int
	PharmaciesCreated        int
	PharmacyProductsInserted int
	FailedProducts           int
	FailedDetails            []string // Детали ошибок для неудачных товаров
}

// AddProductsUseCase добавляет товары в каталог (строит эмбеддинг по name и сохраняет в нормализованную схему).
type AddProductsUseCase struct {
	Repo     ProductRepository
	Embedder Embedder
}

// AddProducts сохраняет список товаров в нормализованную схему с оптимизацией:
// - Группирует товары по уникальным именам
// - Проверяет существование товаров в БД (кеширование)
// - Генерирует embedding батчами (до 2048 за раз) только для новых товаров
// - Создаёт/находит товары в products
// - Создаёт/находит аптеки в pharmacies
// - Создаёт/обновляет связи в pharmacy_products параллельно
// Возвращает ошибку и статистику добавления
func (u *AddProductsUseCase) AddProducts(ctx context.Context, products []*domain.ProductInput) (*AddProductsResult, error) {
	result := &AddProductsResult{
		FailedDetails: make([]string, 0),
	}
	
	if len(products) == 0 {
		return result, nil
	}
	
	logger.Printf("[AddProducts] Начало обработки %d товаров", len(products))

	// Шаг 1: Группируем товары по уникальным именам и нормализуем
	uniqueNames := make(map[string]bool)
	nameToProducts := make(map[string][]*domain.ProductInput)
	
	for _, p := range products {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue // Пропускаем товары без имени
		}
		uniqueNames[name] = true
		nameToProducts[name] = append(nameToProducts[name], p)
	}
	
	// Шаг 2: Проверяем, какие товары уже существуют в БД
	uniqueNamesList := make([]string, 0, len(uniqueNames))
	for name := range uniqueNames {
		uniqueNamesList = append(uniqueNamesList, name)
	}
	
	existingProducts, err := u.Repo.CheckProductsExist(ctx, uniqueNamesList)
	if err != nil {
		logger.Printf("[AddProducts] ОШИБКА проверки существования товаров: %v", err)
		return result, fmt.Errorf("check products exist: %w", err)
	}
	
	newProductsCount := 0
	for _, exists := range existingProducts {
		if !exists {
			newProductsCount++
		}
	}
	logger.Printf("[AddProducts] Найдено новых товаров: %d, существующих: %d", newProductsCount, len(existingProducts)-newProductsCount)
	
	// Шаг 3: Определяем, для каких товаров нужно генерировать embedding
	newProductNames := make([]string, 0)
	for name := range uniqueNames {
		if !existingProducts[name] {
			newProductNames = append(newProductNames, name)
		}
	}
	
	// Шаг 4: Генерируем embedding батчами только для новых товаров
	embeddings := make(map[string][]float32)
	if len(newProductNames) > 0 {
		logger.Printf("[AddProducts] Генерация embeddings для %d новых товаров", len(newProductNames))
		embeddings, err = u.Embedder.EmbedBatch(ctx, newProductNames)
		if err != nil {
			logger.Printf("[AddProducts] ОШИБКА генерации embeddings: %v", err)
			return result, fmt.Errorf("embed batch: %w", err)
		}
		logger.Printf("[AddProducts] Embeddings успешно сгенерированы для %d товаров", len(embeddings))
	}
	
	// Шаг 5: Сохраняем товары батчами (оптимизация производительности)
	nameToProductID := make(map[string]int)
	
	// Разделяем на существующие и новые
	existingNames := make([]string, 0)
	newProducts := make(map[string][]float32)
	
	for name := range nameToProducts {
		if existingProducts[name] {
			existingNames = append(existingNames, name)
		} else {
			emb, ok := embeddings[name]
			if !ok {
				logger.Printf("[AddProducts] ОШИБКА: embedding не найден для товара %s", name)
				return result, fmt.Errorf("embedding not found for product %s", name)
			}
			newProducts[name] = emb
		}
	}
	
	// Batch получение ID существующих товаров
	if len(existingNames) > 0 {
		existingIDs, err := u.Repo.BatchGetProductIDs(ctx, existingNames)
		if err != nil {
			logger.Printf("[AddProducts] ОШИБКА получения ID существующих товаров: %v", err)
			return result, fmt.Errorf("batch get product ids: %w", err)
		}
		for name, id := range existingIDs {
			nameToProductID[name] = id
		}
	}
	
	// Batch сохранение новых товаров
	if len(newProducts) > 0 {
		logger.Printf("[AddProducts] Сохранение %d новых товаров в БД", len(newProducts))
		newIDs, err := u.Repo.BatchSaveProducts(ctx, newProducts)
		if err != nil {
			logger.Printf("[AddProducts] ОШИБКА сохранения товаров: %v", err)
			return result, fmt.Errorf("batch save products: %w", err)
		}
		for name, id := range newIDs {
			nameToProductID[name] = id
		}
		result.ProductsCreated = len(newIDs)
		logger.Printf("[AddProducts] Успешно сохранено %d новых товаров", len(newIDs))
	}
	
	// Шаг 6: Обрабатываем связи товар-аптека параллельно
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	
	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	var pharmaciesCreatedSet sync.Map // map[string]bool для отслеживания созданных аптек
	var successCount int64
	var failedCount int64
	
	logger.Printf("[AddProducts] Начало обработки связей товар-аптека для %d записей", len(products))
	
	for _, p := range products {
		wg.Add(1)
		go func(product *domain.ProductInput) {
			defer wg.Done()
			
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			
			// Проверяем на ошибки
			mu.Lock()
			if firstErr != nil {
				mu.Unlock()
				return
			}
			mu.Unlock()
			
			name := strings.TrimSpace(product.Name)
			if name == "" {
				return
			}
			
			productID, ok := nameToProductID[name]
			if !ok {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("product ID not found for %s", name)
					cancel()
				}
				mu.Unlock()
				return
			}
			
			// Получаем или создаём аптеку
			pharmacyID, created, err := u.Repo.GetOrCreatePharmacy(ctx, product.Address, product.Phone)
			if err != nil {
				mu.Lock()
				failedMsg := fmt.Sprintf("Ошибка создания/получения аптеки %s для товара %s: %v", product.Address, name, err)
				result.FailedDetails = append(result.FailedDetails, failedMsg)
				logger.Printf("[AddProducts] ОШИБКА: %s", failedMsg)
				failedCount++
				if firstErr == nil {
					firstErr = fmt.Errorf("get or create pharmacy %s: %w", product.Address, err)
					cancel()
				}
				mu.Unlock()
				return
			}
			
			// Отслеживаем созданные аптеки
			if created {
				pharmaciesCreatedSet.Store(product.Address, true)
			}
			
			// Парсим цену
			price := parsePrice(product.Price)
			
			// Сохраняем связь товара с аптекой
			if err := u.Repo.SavePharmacyProduct(ctx, productID, pharmacyID, price, product.Qwt); err != nil {
				mu.Lock()
				failedMsg := fmt.Sprintf("Ошибка сохранения связи товар-аптека для %s в %s: %v", name, product.Address, err)
				result.FailedDetails = append(result.FailedDetails, failedMsg)
				logger.Printf("[AddProducts] ОШИБКА: %s", failedMsg)
				failedCount++
				if firstErr == nil {
					firstErr = fmt.Errorf("save pharmacy product link for %s in %s: %w", name, product.Address, err)
					cancel()
				}
				mu.Unlock()
				return
			}
			
			// Успешное добавление
			mu.Lock()
			successCount++
			mu.Unlock()
		}(p)
	}
	
	wg.Wait()
	
	// Подсчитываем созданные аптеки
	pharmaciesCreatedSet.Range(func(key, value interface{}) bool {
		result.PharmaciesCreated++
		return true
	})
	
	result.PharmacyProductsInserted = int(successCount)
	result.FailedProducts = int(failedCount)
	
	logger.Printf("[AddProducts] Завершено. Успешно: %d, Ошибок: %d, Создано аптек: %d", 
		successCount, failedCount, result.PharmaciesCreated)
	
	if firstErr != nil {
		logger.Printf("[AddProducts] Обнаружена критическая ошибка: %v", firstErr)
		return result, firstErr
	}
	
	return result, nil
}

// parsePrice конвертирует строку цены в int (обрабатывает пустые строки и "0").
func parsePrice(priceStr string) int {
	priceStr = strings.TrimSpace(priceStr)
	if priceStr == "" || priceStr == "0" {
		return 0
	}
	price, err := strconv.Atoi(priceStr)
	if err != nil {
		return 0
	}
	return price
}

// parseQwt конвертирует qwt из разных форматов (строка, null, число) в int.
// Возвращает (qwt, isValid).
// Если qwt невалидное или < 0, возвращает (0, false) - запись нужно пропустить.
func parseQwt(qwt interface{}) (int, bool) {
	if qwt == nil {
		return 0, true // null → 0, валидно
	}
	
	switch v := qwt.(type) {
	case int:
		if v < 0 {
			return 0, false // отрицательное → невалидно
		}
		return v, true
	case float64:
		// JSON числа могут приходить как float64
		if v < 0 {
			return 0, false
		}
		return int(v), true
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return 0, true // пустая строка → 0, валидно
		}
		qwtInt, err := strconv.Atoi(v)
		if err != nil {
			return 0, false // не приводится к числу → невалидно
		}
		if qwtInt < 0 {
			return 0, false // отрицательное → невалидно
		}
		return qwtInt, true
	default:
		return 0, false // неизвестный тип → невалидно
	}
}
