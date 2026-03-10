package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"k_ai-one/internal/app"
	"k_ai-one/internal/domain"
)

// OrderRepository реализует app.OrderRepository поверх PostgreSQL.
type OrderRepository struct {
	pool        *pgxpool.Pool
	productRepo app.ProductRepository // Для уменьшения qwt при создании заказа
	minOrderAmount int // Минимальная сумма заказа
}

// NewOrderRepository создаёт репозиторий заказов.
func NewOrderRepository(pool *pgxpool.Pool, productRepo app.ProductRepository, minOrderAmount int) *OrderRepository {
	return &OrderRepository{
		pool:        pool,
		productRepo: productRepo,
		minOrderAmount: minOrderAmount,
	}
}

// CreateOrder создаёт новый заказ, автоматически рассчитывает total_amount, уменьшает qwt товаров и возвращает ID заказа.
func (r *OrderRepository) CreateOrder(ctx context.Context, order *domain.OrderInput) (int, error) {
	// Начинаем транзакцию
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Проверяем наличие, валидируем товары и сохраняем productID для каждого товара
	type itemInfo struct {
		productID int
		quantity  int
		price     int
	}
	itemsInfo := make(map[string]itemInfo) // map[productName]itemInfo

	for _, item := range order.Items {
		if item.Quantity <= 0 {
			return 0, fmt.Errorf("количество товара %s должно быть больше 0", item.ProductName)
		}
		if item.Price <= 0 {
			return 0, fmt.Errorf("цена товара %s должна быть больше 0", item.ProductName)
		}

		// Получаем товар по названию
		product, err := r.productRepo.GetProductByName(ctx, item.ProductName)
		if err != nil {
			return 0, fmt.Errorf("товар %s не найден в базе: %w", item.ProductName, err)
		}

		// Проверяем наличие товара
		if product.Qwt < item.Quantity {
			return 0, fmt.Errorf("недостаточно товара %s в наличии (требуется %d, в наличии %d)",
				item.ProductName, item.Quantity, product.Qwt)
		}

		// Сохраняем информацию о товаре для дальнейшего использования
		itemsInfo[item.ProductName] = itemInfo{
			productID: product.ID,
			quantity:  item.Quantity,
			price:     item.Price,
		}
	}

	// 2. Рассчитываем total_amount автоматически (price × quantity для каждого товара)
	totalAmount := 0
	for _, info := range itemsInfo {
		totalAmount += info.price * info.quantity
	}

	// 3. Проверяем минимальную сумму заказа
	if totalAmount < r.minOrderAmount {
		return 0, fmt.Errorf("минимальная сумма заказа составляет %d тенге. Текущая сумма: %d тенге",
			r.minOrderAmount, totalAmount)
	}

	// 4. Уменьшаем qwt для каждого товара в заказе (проверка уже выполнена выше)
	for _, item := range order.Items {
		info := itemsInfo[item.ProductName]

		// Уменьшаем количество товара
		if err := r.productRepo.DecreaseProductQuantity(ctx, info.productID, info.quantity); err != nil {
			return 0, fmt.Errorf("уменьшение количества для %s: %w", item.ProductName, err)
		}
	}

	// 5. Создаём заказ с рассчитанной суммой
	itemsJSON, err := json.Marshal(order.Items)
	if err != nil {
		return 0, fmt.Errorf("marshal items: %w", err)
	}

	var orderID int
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			customer_name,
			customer_phone,
			delivery_address,
			total_amount,
			items
		) VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, order.CustomerName, order.CustomerPhone, order.DeliveryAddress,
		totalAmount, string(itemsJSON)).Scan(&orderID)
	if err != nil {
		return 0, fmt.Errorf("create order: %w", err)
	}

	// Коммитим транзакцию
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit transaction: %w", err)
	}

	return orderID, nil
}
