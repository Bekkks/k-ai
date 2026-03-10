package postgres

import (
	"context"
	"fmt"
	"log"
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
// Если товар с таким product_id уже существует, обновляет его.
// Если embedding == nil, embedding не обновляется.
func (r *ProductRepository) SaveProduct(ctx context.Context, product *domain.Product, embedding []float32) (int, error) {
	var productID int
	
	// Если есть product_id, используем его для уникальности, иначе name
	if product.ProductID != "" {
		if embedding != nil {
			vec := pgvector.NewVector(embedding)
			err := r.pool.QueryRow(ctx, `
				INSERT INTO products (product_id, name, description, qwt, price, embedding)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (product_id) DO UPDATE SET 
					name = EXCLUDED.name,
					description = EXCLUDED.description,
					qwt = EXCLUDED.qwt,
					price = EXCLUDED.price,
					embedding = EXCLUDED.embedding,
					updated_at = NOW()
				RETURNING id
			`, product.ProductID, product.Name, product.Description, product.Qwt, product.Price, vec).Scan(&productID)
			if err != nil {
				return 0, fmt.Errorf("save product: %w", err)
			}
		} else {
			// Обновление без embedding
			err := r.pool.QueryRow(ctx, `
				INSERT INTO products (product_id, name, description, qwt, price)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (product_id) DO UPDATE SET 
					name = EXCLUDED.name,
					description = EXCLUDED.description,
					qwt = EXCLUDED.qwt,
					price = EXCLUDED.price,
					updated_at = NOW()
				RETURNING id
			`, product.ProductID, product.Name, product.Description, product.Qwt, product.Price).Scan(&productID)
			if err != nil {
				return 0, fmt.Errorf("save product: %w", err)
			}
		}
	} else {
		// Если нет product_id, используем name (для обратной совместимости)
		if embedding != nil {
			vec := pgvector.NewVector(embedding)
			err := r.pool.QueryRow(ctx, `
				INSERT INTO products (name, description, qwt, price, embedding)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (name) DO UPDATE SET 
					description = EXCLUDED.description,
					qwt = EXCLUDED.qwt,
					price = EXCLUDED.price,
					embedding = EXCLUDED.embedding,
					updated_at = NOW()
				RETURNING id
			`, product.Name, product.Description, product.Qwt, product.Price, vec).Scan(&productID)
			if err != nil {
				return 0, fmt.Errorf("save product: %w", err)
			}
		} else {
			// Обновление без embedding
			err := r.pool.QueryRow(ctx, `
				INSERT INTO products (name, description, qwt, price)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (name) DO UPDATE SET 
					description = EXCLUDED.description,
					qwt = EXCLUDED.qwt,
					price = EXCLUDED.price,
					updated_at = NOW()
				RETURNING id
			`, product.Name, product.Description, product.Qwt, product.Price).Scan(&productID)
			if err != nil {
				return 0, fmt.Errorf("save product: %w", err)
			}
		}
	}
	return productID, nil
}

// SearchProductsByVector возвращает до limit товаров, ближайших по косинусному расстоянию к embedding.
// Возвращает полную информацию о товаре включая qwt и price.
// Игнорирует товары без embedding (NULL).
func (r *ProductRepository) SearchProductsByVector(ctx context.Context, embedding []float32, limit int) ([]*domain.Product, error) {
	if limit <= 0 {
		limit = 10
	}
	vec := pgvector.NewVector(embedding)
	
	// Проверяем количество товаров с embedding
	var totalCount int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE embedding IS NOT NULL`).Scan(&totalCount)
	if err == nil {
		log.Printf("[SearchProductsByVector] Total products with embedding: %d", totalCount)
	}
	
	rows, err := r.pool.Query(ctx,
		`SELECT id, product_id, name, description, qwt, price, 
		        (embedding <=> $1) as distance
		 FROM products
		 WHERE embedding IS NOT NULL
		 ORDER BY embedding <=> $1 LIMIT $2`,
		vec, limit)
	if err != nil {
		return nil, fmt.Errorf("search products: %w", err)
	}
	defer rows.Close()
	var out []*domain.Product
	for rows.Next() {
		p := new(domain.Product)
		var productID *string
		var description *string
		var distance float64
		if err := rows.Scan(&p.ID, &productID, &p.Name, &description, &p.Qwt, &p.Price, &distance); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		if productID != nil {
			p.ProductID = *productID
		}
		if description != nil {
			p.Description = *description
		}
		log.Printf("[SearchProductsByVector] Found product: %s (id=%d, distance=%.4f)", p.Name, p.ID, distance)
		out = append(out, p)
	}
	log.Printf("[SearchProductsByVector] Returning %d products", len(out))
	return out, rows.Err()
}

// SearchProductsByText выполняет текстовый поиск товаров по имени и описанию (ILIKE).
func (r *ProductRepository) SearchProductsByText(ctx context.Context, query string, limit int) ([]*domain.Product, error) {
	if limit <= 0 {
		limit = 10
	}
	
	searchPattern := "%" + strings.ToLower(query) + "%"
	rows, err := r.pool.Query(ctx,
		`SELECT id, product_id, name, description, qwt, price 
		 FROM products
		 WHERE LOWER(name) LIKE $1 OR LOWER(description) LIKE $1
		 ORDER BY 
		   CASE 
		     WHEN LOWER(name) LIKE $1 THEN 1
		     WHEN LOWER(description) LIKE $1 THEN 2
		   END,
		   name
		 LIMIT $2`,
		searchPattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search products by text: %w", err)
	}
	defer rows.Close()
	var out []*domain.Product
	for rows.Next() {
		p := new(domain.Product)
		var productID *string
		var description *string
		if err := rows.Scan(&p.ID, &productID, &p.Name, &description, &p.Qwt, &p.Price); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		if productID != nil {
			p.ProductID = *productID
		}
		if description != nil {
			p.Description = *description
		}
		log.Printf("[SearchProductsByText] Found product: %s (id=%d)", p.Name, p.ID)
		out = append(out, p)
	}
	log.Printf("[SearchProductsByText] Returning %d products", len(out))
	return out, rows.Err()
}

// CheckProductsExist проверяет существование товаров по product_id или именам.
// Возвращает map[key]exists где key - это product_id или name.
func (r *ProductRepository) CheckProductsExist(ctx context.Context, productIDs []string, names []string) (map[string]bool, error) {
	result := make(map[string]bool)
	
	// Проверяем по product_id
	if len(productIDs) > 0 {
		for _, pid := range productIDs {
			result[pid] = false
		}
		rows, err := r.pool.Query(ctx, `
			SELECT product_id FROM products WHERE product_id = ANY($1)
		`, productIDs)
		if err != nil {
			return nil, fmt.Errorf("check products exist by product_id: %w", err)
		}
		for rows.Next() {
			var pid string
			if err := rows.Scan(&pid); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan product_id: %w", err)
			}
			result[pid] = true
		}
		rows.Close()
	}
	
	// Проверяем по именам
	if len(names) > 0 {
		for _, name := range names {
			result[name] = false
		}
		rows, err := r.pool.Query(ctx, `
			SELECT name FROM products WHERE name = ANY($1)
		`, names)
		if err != nil {
			return nil, fmt.Errorf("check products exist by name: %w", err)
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan product name: %w", err)
			}
			result[name] = true
		}
		rows.Close()
	}
	
	return result, nil
}

// GetProductByID возвращает товар по внутреннему ID.
func (r *ProductRepository) GetProductByID(ctx context.Context, productID int) (*domain.Product, error) {
	p := new(domain.Product)
	var extProductID *string
	var description *string
	err := r.pool.QueryRow(ctx, `
		SELECT id, product_id, name, description, qwt, price 
		FROM products WHERE id = $1
	`, productID).Scan(&p.ID, &extProductID, &p.Name, &description, &p.Qwt, &p.Price)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("товар с ID %d не найден", productID)
		}
		return nil, fmt.Errorf("get product by id: %w", err)
	}
	if extProductID != nil {
		p.ProductID = *extProductID
	}
	if description != nil {
		p.Description = *description
	}
	return p, nil
}

// GetProductByName возвращает товар по имени.
func (r *ProductRepository) GetProductByName(ctx context.Context, name string) (*domain.Product, error) {
	p := new(domain.Product)
	var extProductID *string
	var description *string
	err := r.pool.QueryRow(ctx, `
		SELECT id, product_id, name, description, qwt, price 
		FROM products WHERE name = $1
	`, name).Scan(&p.ID, &extProductID, &p.Name, &description, &p.Qwt, &p.Price)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("товар '%s' не найден", name)
		}
		return nil, fmt.Errorf("get product by name: %w", err)
	}
	if extProductID != nil {
		p.ProductID = *extProductID
	}
	if description != nil {
		p.Description = *description
	}
	return p, nil
}

// BatchSaveProducts сохраняет несколько товаров батчем.
// products - map[key]*Product где key - это product_id или name
// embeddings - map[key][]float32 где key соответствует products
// Возвращает map[key]productID
func (r *ProductRepository) BatchSaveProducts(ctx context.Context, products map[string]*domain.Product, embeddings map[string][]float32) (map[string]int, error) {
	if len(products) == 0 {
		return make(map[string]int), nil
	}
	
	result := make(map[string]int)
	const batchSize = 1000
	
	// Подготавливаем данные для batch INSERT
	type productData struct {
		key       string
		product   *domain.Product
		embedding pgvector.Vector
	}
	
	productList := make([]productData, 0, len(products))
	for key, product := range products {
		emb, ok := embeddings[key]
		if !ok {
			return nil, fmt.Errorf("embedding not found for product key: %s", key)
		}
		productList = append(productList, productData{
			key:       key,
			product:   product,
			embedding: pgvector.NewVector(emb),
		})
	}
	
	// Разделяем товары на две группы: с product_id и без
	productsWithID := make([]productData, 0)
	productsWithoutID := make([]productData, 0)
	
	for _, p := range productList {
		if p.product.ProductID != "" {
			productsWithID = append(productsWithID, p)
		} else {
			productsWithoutID = append(productsWithoutID, p)
		}
	}
	
	// Обрабатываем товары с product_id
	if len(productsWithID) > 0 {
		for i := 0; i < len(productsWithID); i += batchSize {
			end := i + batchSize
			if end > len(productsWithID) {
				end = len(productsWithID)
			}
			batch := productsWithID[i:end]
			
			query := `INSERT INTO products (product_id, name, description, qwt, price, embedding) VALUES `
			args := make([]interface{}, 0, len(batch)*6)
			placeholders := make([]string, 0, len(batch))
			
			for idx, p := range batch {
				placeholder := fmt.Sprintf("($%d, $%d, $%d, $%d, $%d, $%d)", 
					idx*6+1, idx*6+2, idx*6+3, idx*6+4, idx*6+5, idx*6+6)
				placeholders = append(placeholders, placeholder)
				args = append(args, p.product.ProductID, p.product.Name, p.product.Description, 
					p.product.Qwt, p.product.Price, p.embedding)
			}
			
			query += strings.Join(placeholders, ", ")
			query += ` ON CONFLICT (product_id) DO UPDATE SET 
				name = EXCLUDED.name,
				description = EXCLUDED.description,
				qwt = EXCLUDED.qwt,
				price = EXCLUDED.price,
				embedding = EXCLUDED.embedding,
				updated_at = NOW()
			RETURNING id, product_id as key`
			
			rows, err := r.pool.Query(ctx, query, args...)
			if err != nil {
				return nil, fmt.Errorf("batch save products with id: %w", err)
			}
			
			for rows.Next() {
				var id int
				var key string
				if err := rows.Scan(&id, &key); err != nil {
					rows.Close()
					return nil, fmt.Errorf("scan batch product: %w", err)
				}
				result[key] = id
			}
			rows.Close()
		}
	}
	
	// Обрабатываем товары без product_id (используем name для конфликта)
	if len(productsWithoutID) > 0 {
		for i := 0; i < len(productsWithoutID); i += batchSize {
			end := i + batchSize
			if end > len(productsWithoutID) {
				end = len(productsWithoutID)
			}
			batch := productsWithoutID[i:end]
			
			query := `INSERT INTO products (product_id, name, description, qwt, price, embedding) VALUES `
			args := make([]interface{}, 0, len(batch)*6)
			placeholders := make([]string, 0, len(batch))
			
			for idx, p := range batch {
				placeholder := fmt.Sprintf("($%d, $%d, $%d, $%d, $%d, $%d)", 
					idx*6+1, idx*6+2, idx*6+3, idx*6+4, idx*6+5, idx*6+6)
				placeholders = append(placeholders, placeholder)
				args = append(args, nil, p.product.Name, p.product.Description, 
					p.product.Qwt, p.product.Price, p.embedding)
			}
			
			query += strings.Join(placeholders, ", ")
			// Используем простой ON CONFLICT (name) - PostgreSQL автоматически использует частичный индекс
			// где product_id IS NULL, так как он единственный уникальный индекс на name
			query += ` ON CONFLICT (name) DO UPDATE SET 
				description = EXCLUDED.description,
				qwt = EXCLUDED.qwt,
				price = EXCLUDED.price,
				embedding = EXCLUDED.embedding,
				updated_at = NOW()
			RETURNING id, name as key`
			
			rows, err := r.pool.Query(ctx, query, args...)
			if err != nil {
				return nil, fmt.Errorf("batch save products without id: %w", err)
			}
			
			for rows.Next() {
				var id int
				var key string
				if err := rows.Scan(&id, &key); err != nil {
					rows.Close()
					return nil, fmt.Errorf("scan batch product: %w", err)
				}
				result[key] = id
			}
			rows.Close()
		}
	}
	
	return result, nil
}

// BatchGetProductIDs получает ID товаров по product_id или именам батчем.
// Возвращает map[key]productID где key - это product_id или name.
func (r *ProductRepository) BatchGetProductIDs(ctx context.Context, productIDs []string, names []string) (map[string]int, error) {
	result := make(map[string]int)
	
	// Получаем по product_id
	if len(productIDs) > 0 {
		rows, err := r.pool.Query(ctx, `
			SELECT id, product_id FROM products WHERE product_id = ANY($1)
		`, productIDs)
		if err != nil {
			return nil, fmt.Errorf("batch get product ids by product_id: %w", err)
		}
		for rows.Next() {
			var id int
			var pid string
			if err := rows.Scan(&id, &pid); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan product id: %w", err)
			}
			result[pid] = id
		}
		rows.Close()
	}
	
	// Получаем по именам
	if len(names) > 0 {
		rows, err := r.pool.Query(ctx, `
			SELECT id, name FROM products WHERE name = ANY($1)
		`, names)
		if err != nil {
			return nil, fmt.Errorf("batch get product ids by name: %w", err)
		}
		for rows.Next() {
			var id int
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan product id: %w", err)
			}
			result[name] = id
		}
		rows.Close()
	}
	
	return result, nil
}

// CheckProductAvailability проверяет наличие товара (qwt >= quantity).
func (r *ProductRepository) CheckProductAvailability(ctx context.Context, productID int, quantity int) (bool, error) {
	var currentQwt int
	err := r.pool.QueryRow(ctx, `
		SELECT qwt FROM products WHERE id = $1
	`, productID).Scan(&currentQwt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, fmt.Errorf("товар с ID %d не найден", productID)
		}
		return false, fmt.Errorf("check product availability: %w", err)
	}
	return currentQwt >= quantity, nil
}

// DecreaseProductQuantity уменьшает количество товара (qwt -= quantity).
func (r *ProductRepository) DecreaseProductQuantity(ctx context.Context, productID int, quantity int) error {
	result, err := r.pool.Exec(ctx, `
		UPDATE products
		SET qwt = qwt - $1, updated_at = NOW()
		WHERE id = $2 AND qwt >= $1
	`, quantity, productID)
	if err != nil {
		return fmt.Errorf("decrease product quantity: %w", err)
	}
	
	if result.RowsAffected() == 0 {
		return fmt.Errorf("недостаточно товара в наличии или товар не найден")
	}
	
	return nil
}
