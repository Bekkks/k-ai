package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvec "github.com/pgvector/pgvector-go/pgx"

	"k_ai-one/internal/domain"
)

// ProductRepository реализует app.ProductRepository поверх PostgreSQL + pgvector.
type ProductRepository struct {
	pool *pgxpool.Pool
}

// NewProductRepository создаёт репозиторий (миграции должны быть выполнены отдельно).
func NewProductRepository(ctx context.Context, databaseURL string) (*ProductRepository, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &ProductRepository{pool: pool}, nil
}

// Close закрывает пул соединений.
func (r *ProductRepository) Close() {
	r.pool.Close()
}

// GetPool возвращает пул соединений (для использования в других репозиториях).
func (r *ProductRepository) GetPool() *pgxpool.Pool {
	return r.pool
}

// SaveProduct сохраняет товар с эмбеддингом и возвращает его ID.
// Если товар с таким именем уже существует, возвращает его ID.
func (r *ProductRepository) SaveProduct(ctx context.Context, name string, embedding []float32) (int, error) {
	vec := pgvector.NewVector(embedding)
	var productID int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO products (name, embedding)
		VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE SET embedding = EXCLUDED.embedding
		RETURNING id
	`, name, vec).Scan(&productID)
	if err != nil {
		return 0, fmt.Errorf("save product: %w", err)
	}
	return productID, nil
}

// SearchProductsByVector возвращает до limit товаров, ближайших по косинусному расстоянию к embedding.
func (r *ProductRepository) SearchProductsByVector(ctx context.Context, embedding []float32, limit int) ([]*domain.Product, error) {
	if limit <= 0 {
		limit = 5
	}
	vec := pgvector.NewVector(embedding)
	rows, err := r.pool.Query(ctx,
		`SELECT id, name FROM products
		 ORDER BY embedding <=> $1 LIMIT $2`,
		vec, limit)
	if err != nil {
		return nil, fmt.Errorf("search products: %w", err)
	}
	defer rows.Close()
	var out []*domain.Product
	for rows.Next() {
		p := new(domain.Product)
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetOrCreatePharmacy получает или создаёт аптеку по адресу и возвращает её ID и флаг создания.
// Возвращает (pharmacyID, created, error) где created=true если аптека была создана, false если обновлена.
func (r *ProductRepository) GetOrCreatePharmacy(ctx context.Context, address, phone string) (int, bool, error) {
	// Сначала проверяем, существует ли аптека
	var existingID int
	err := r.pool.QueryRow(ctx, `SELECT id FROM pharmacies WHERE address = $1`, address).Scan(&existingID)
	
	// Преобразуем пустую строку в NULL для PostgreSQL
	var phoneValue interface{} = phone
	if phone == "" {
		phoneValue = nil
	}
	
	var pharmacyID int
	var created bool
	
	if err != nil {
		// Аптека не существует - создаем новую
		if err == pgx.ErrNoRows {
			err = r.pool.QueryRow(ctx, `
				INSERT INTO pharmacies (address, phone)
				VALUES ($1, $2)
				RETURNING id
			`, address, phoneValue).Scan(&pharmacyID)
			if err != nil {
				return 0, false, fmt.Errorf("get or create pharmacy: %w", err)
			}
			created = true
		} else {
			return 0, false, fmt.Errorf("get or create pharmacy: %w", err)
		}
	} else {
		// Аптека существует - обновляем телефон
		_, err = r.pool.Exec(ctx, `
			UPDATE pharmacies
			SET phone = $1
			WHERE address = $2
		`, phoneValue, address)
		if err != nil {
			return 0, false, fmt.Errorf("update pharmacy phone: %w", err)
		}
		pharmacyID = existingID
		created = false
	}
	
	return pharmacyID, created, nil
}

// SavePharmacyProduct сохраняет или обновляет связь товара с аптекой (цена и количество).
func (r *ProductRepository) SavePharmacyProduct(ctx context.Context, productID, pharmacyID int, price int, qwt int) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO pharmacy_products (product_id, pharmacy_id, price, qwt)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (product_id, pharmacy_id) 
		DO UPDATE SET price = EXCLUDED.price, qwt = EXCLUDED.qwt
	`, productID, pharmacyID, price, qwt)
	if err != nil {
		return fmt.Errorf("save pharmacy product: %w", err)
	}
	return nil
}

// FindPharmaciesWithProduct находит все аптеки, где товар есть в наличии (qwt > 0).
func (r *ProductRepository) FindPharmaciesWithProduct(ctx context.Context, productID int) ([]*domain.PharmacyWithProduct, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT 
			p.id,
			p.address,
			p.phone,
			pp.price,
			pp.qwt
		FROM pharmacy_products pp
		JOIN pharmacies p ON pp.pharmacy_id = p.id
		WHERE pp.product_id = $1 AND pp.qwt > 0
		ORDER BY pp.price ASC
	`, productID)
	if err != nil {
		return nil, fmt.Errorf("find pharmacies with product: %w", err)
	}
	defer rows.Close()
	var out []*domain.PharmacyWithProduct
	for rows.Next() {
		pp := new(domain.PharmacyWithProduct)
		var phone *string
		if err := rows.Scan(&pp.PharmacyID, &pp.Address, &phone, &pp.Price, &pp.Qwt); err != nil {
			return nil, fmt.Errorf("scan pharmacy with product: %w", err)
		}
		if phone != nil {
			pp.Phone = *phone
		}
		out = append(out, pp)
	}
	return out, rows.Err()
}

// UpdatePharmacyPhones обновляет номера телефонов аптек по их адресам.
// Принимает map[address]phone и обновляет соответствующие записи.
func (r *ProductRepository) UpdatePharmacyPhones(ctx context.Context, phones map[string]string) error {
	for address, phone := range phones {
		var phoneValue interface{} = phone
		if phone == "" {
			phoneValue = nil
		}
		_, err := r.pool.Exec(ctx, `
			UPDATE pharmacies
			SET phone = $1
			WHERE address = $2
		`, phoneValue, address)
		if err != nil {
			return fmt.Errorf("update pharmacy phone for %s: %w", address, err)
		}
	}
	return nil
}

// CheckProductsExist проверяет существование товаров по именам.
// Возвращает map[name]exists (true если товар существует).
func (r *ProductRepository) CheckProductsExist(ctx context.Context, names []string) (map[string]bool, error) {
	if len(names) == 0 {
		return make(map[string]bool), nil
	}
	
	result := make(map[string]bool)
	// Инициализируем все как false
	for _, name := range names {
		result[name] = false
	}
	
	rows, err := r.pool.Query(ctx, `
		SELECT name FROM products WHERE name = ANY($1)
	`, names)
	if err != nil {
		return nil, fmt.Errorf("check products exist: %w", err)
	}
	defer rows.Close()
	
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan product name: %w", err)
		}
		result[name] = true
	}
	
	return result, rows.Err()
}

// GetProductIDByName возвращает ID товара по имени, если он существует.
// Если товар не найден, возвращает 0, nil.
func (r *ProductRepository) GetProductIDByName(ctx context.Context, name string) (int, error) {
	var productID int
	err := r.pool.QueryRow(ctx, `
		SELECT id FROM products WHERE name = $1
	`, name).Scan(&productID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil // Товар не найден - это нормально
		}
		return 0, fmt.Errorf("get product id by name: %w", err)
	}
	return productID, nil
}

// BatchGetProductIDs получает ID товаров по именам батчем.
// Возвращает map[name]productID (только для существующих товаров).
func (r *ProductRepository) BatchGetProductIDs(ctx context.Context, names []string) (map[string]int, error) {
	if len(names) == 0 {
		return make(map[string]int), nil
	}
	
	result := make(map[string]int)
	rows, err := r.pool.Query(ctx, `
		SELECT id, name FROM products WHERE name = ANY($1)
	`, names)
	if err != nil {
		return nil, fmt.Errorf("batch get product ids: %w", err)
	}
	defer rows.Close()
	
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan product id: %w", err)
		}
		result[name] = id
	}
	
	return result, rows.Err()
}

// BatchSaveProducts сохраняет несколько товаров батчем используя COPY или batch INSERT.
// Возвращает map[name]productID.
func (r *ProductRepository) BatchSaveProducts(ctx context.Context, products map[string][]float32) (map[string]int, error) {
	if len(products) == 0 {
		return make(map[string]int), nil
	}
	
	// Используем batch INSERT с ON CONFLICT для эффективности
	// PostgreSQL может обработать много строк за один запрос
	result := make(map[string]int)
	
	// Подготавливаем данные для batch INSERT
	type productData struct {
		name      string
		embedding pgvector.Vector
	}
	
	productList := make([]productData, 0, len(products))
	nameOrder := make([]string, 0, len(products))
	
	for name, emb := range products {
		productList = append(productList, productData{
			name:      name,
			embedding: pgvector.NewVector(emb),
		})
		nameOrder = append(nameOrder, name)
	}
	
	// Используем COPY для максимальной производительности (самый быстрый способ)
	// Но COPY не поддерживает ON CONFLICT напрямую, поэтому используем временную таблицу
	// или делаем batch INSERT с VALUES
	
	// Вариант 1: Batch INSERT с VALUES (проще и достаточно быстро)
	// Разбиваем на батчи по 1000 для избежания слишком больших запросов
	const batchSize = 1000
	
	for i := 0; i < len(productList); i += batchSize {
		end := i + batchSize
		if end > len(productList) {
			end = len(productList)
		}
		batch := productList[i:end]
		
		// Строим batch INSERT запрос
		query := `INSERT INTO products (name, embedding) VALUES `
		args := make([]interface{}, 0, len(batch)*2)
		placeholders := make([]string, 0, len(batch))
		
		for idx, p := range batch {
			placeholder := fmt.Sprintf("($%d, $%d)", idx*2+1, idx*2+2)
			placeholders = append(placeholders, placeholder)
			args = append(args, p.name, p.embedding)
		}
		
		query += strings.Join(placeholders, ", ")
		query += ` ON CONFLICT (name) DO UPDATE SET embedding = EXCLUDED.embedding RETURNING id, name`
		
		rows, err := r.pool.Query(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("batch save products: %w", err)
		}
		
		for rows.Next() {
			var id int
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan batch product: %w", err)
			}
			result[name] = id
		}
		rows.Close()
	}
	
	return result, nil
}

// DecreaseProductQuantity уменьшает количество товара в аптеке.
// Возвращает ошибку, если qwt < quantity или товар/аптека не найдены.
func (r *ProductRepository) DecreaseProductQuantity(ctx context.Context, productID, pharmacyID, quantity int) error {
	result, err := r.pool.Exec(ctx, `
		UPDATE pharmacy_products
		SET qwt = qwt - $1
		WHERE product_id = $2 AND pharmacy_id = $3 AND qwt >= $1
	`, quantity, productID, pharmacyID)
	if err != nil {
		return fmt.Errorf("decrease product quantity: %w", err)
	}
	
	if result.RowsAffected() == 0 {
		return fmt.Errorf("недостаточно товара в наличии или товар/аптека не найдены")
	}
	
	return nil
}

// GetPharmacyIDByAddress возвращает ID аптеки по адресу.
func (r *ProductRepository) GetPharmacyIDByAddress(ctx context.Context, address string) (int, error) {
	var pharmacyID int
	err := r.pool.QueryRow(ctx, `SELECT id FROM pharmacies WHERE address = $1`, address).Scan(&pharmacyID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, fmt.Errorf("аптека с адресом %s не найдена", address)
		}
		return 0, fmt.Errorf("get pharmacy id by address: %w", err)
	}
	return pharmacyID, nil
}
