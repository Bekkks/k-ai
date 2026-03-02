package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"k_ai-one/internal/app"
	"k_ai-one/internal/domain"
)

// OrderRepository реализует app.OrderRepository поверх PostgreSQL.
type OrderRepository struct {
	pool        *pgxpool.Pool
	productRepo app.ProductRepository // Для уменьшения qwt при создании заказа
}

// NewOrderRepository создаёт репозиторий заказов.
func NewOrderRepository(pool *pgxpool.Pool, productRepo app.ProductRepository) *OrderRepository {
	return &OrderRepository{
		pool:        pool,
		productRepo: productRepo,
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

	// 1. Получаем ID аптеки (используем tx для консистентности)
	var pharmacyID int
	err = tx.QueryRow(ctx, `SELECT id FROM pharmacies WHERE address = $1`, order.PharmacyAddress).Scan(&pharmacyID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, fmt.Errorf("аптека с адресом %s не найдена", order.PharmacyAddress)
		}
		return 0, fmt.Errorf("get pharmacy id: %w", err)
	}

	// 2. Проверяем наличие, валидируем товары и сохраняем productID для каждого товара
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

		// Получаем product_id по названию товара (используем tx)
		var productID int
		err = tx.QueryRow(ctx, `SELECT id FROM products WHERE name = $1`, item.ProductName).Scan(&productID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return 0, fmt.Errorf("товар %s не найден в базе", item.ProductName)
			}
			return 0, fmt.Errorf("get product id for %s: %w", item.ProductName, err)
		}

		// Проверяем наличие товара перед уменьшением
		var currentQwt int
		err = tx.QueryRow(ctx, `
			SELECT qwt FROM pharmacy_products 
			WHERE product_id = $1 AND pharmacy_id = $2
		`, productID, pharmacyID).Scan(&currentQwt)
		if err != nil {
			if err == pgx.ErrNoRows {
				return 0, fmt.Errorf("товар %s не найден в аптеке %s", item.ProductName, order.PharmacyAddress)
			}
			return 0, fmt.Errorf("проверка наличия товара %s: %w", item.ProductName, err)
		}

		if currentQwt < item.Quantity {
			return 0, fmt.Errorf("недостаточно товара %s в наличии в аптеке %s (требуется %d, в наличии %d)", 
				item.ProductName, order.PharmacyAddress, item.Quantity, currentQwt)
		}

		// Сохраняем информацию о товаре для дальнейшего использования
		itemsInfo[item.ProductName] = itemInfo{
			productID: productID,
			quantity:  item.Quantity,
			price:     item.Price,
		}
	}

	// 3. Рассчитываем total_amount автоматически (price × quantity для каждого товара)
	totalAmount := 0
	for _, info := range itemsInfo {
		totalAmount += info.price * info.quantity
	}
	
	// 4. Определяем delivery_address если сумма < 15000
	if order.DeliveryAddress == "" {
		if totalAmount < 15000 {
			order.DeliveryAddress = "Самовывоз"
		} else {
			return 0, fmt.Errorf("адрес доставки обязателен для заказов от 15000 тг")
		}
	} else if totalAmount < 15000 && order.DeliveryAddress != "Самовывоз" {
		// Если сумма < 15000, но указан адрес доставки, ставим "Самовывоз"
		order.DeliveryAddress = "Самовывоз"
	}

	// 5. Уменьшаем qwt для каждого товара в заказе (проверка уже выполнена выше)
	for _, item := range order.Items {
		info := itemsInfo[item.ProductName]

		// Уменьшаем количество товара в аптеке (используем tx)
		result, err := tx.Exec(ctx, `
			UPDATE pharmacy_products
			SET qwt = qwt - $1
			WHERE product_id = $2 AND pharmacy_id = $3 AND qwt >= $1
		`, info.quantity, info.productID, pharmacyID)
		if err != nil {
			return 0, fmt.Errorf("уменьшение количества для %s: %w", item.ProductName, err)
		}
		
		if result.RowsAffected() == 0 {
			return 0, fmt.Errorf("недостаточно товара %s в наличии в аптеке %s (требуется %d, но недостаточно)", 
				item.ProductName, order.PharmacyAddress, info.quantity)
		}
	}

	// 6. Создаём заказ с рассчитанной суммой
	itemsJSON, err := json.Marshal(order.Items)
	if err != nil {
		return 0, fmt.Errorf("marshal items: %w", err)
	}

	var orderID int
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			customer_name,
			customer_phone,
			payment_method,
			delivery_address,
			pharmacy_address,
			pharmacy_phone,
			total_amount,
			items
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`, order.CustomerName, order.CustomerPhone, order.PaymentMethod,
		order.DeliveryAddress, order.PharmacyAddress, order.PharmacyPhone,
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
