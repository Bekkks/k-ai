package postgres

import (
	"context"
	"fmt"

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

// NewProductRepository создаёт репозиторий и при первом использовании пула выполняет миграции (extension + table).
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
	if _, err := pool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
		return nil, fmt.Errorf("create extension: %w", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS products (
		id text PRIMARY KEY,
		name text NOT NULL,
		characteristics text,
		price double precision NOT NULL,
		availability integer NOT NULL,
		embedding vector(1536)
	)`); err != nil {
		return nil, fmt.Errorf("create table: %w", err)
	}
	return &ProductRepository{pool: pool}, nil
}

// Close закрывает пул соединений.
func (r *ProductRepository) Close() {
	r.pool.Close()
}

// Save сохраняет или обновляет товар с заданным эмбеддингом.
func (r *ProductRepository) Save(ctx context.Context, p *domain.Product, embedding []float32) error {
	vec := pgvector.NewVector(embedding)
	_, err := r.pool.Exec(ctx, `INSERT INTO products (id, name, characteristics, price, availability, embedding)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO UPDATE SET name=$2, characteristics=$3, price=$4, availability=$5, embedding=$6`,
		p.ID, p.Name, p.Characteristics, p.Price, p.Availability, vec)
	return err
}

// SearchByVector возвращает до limit товаров, ближайших по косинусному расстоянию к embedding.
func (r *ProductRepository) SearchByVector(ctx context.Context, embedding []float32, limit int) ([]*domain.Product, error) {
	if limit <= 0 {
		limit = 5
	}
	vec := pgvector.NewVector(embedding)
	rows, err := r.pool.Query(ctx,
		`SELECT id, name, characteristics, price, availability FROM products
		 ORDER BY embedding <=> $1 LIMIT $2`,
		vec, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Product
	for rows.Next() {
		p := new(domain.Product)
		if err := rows.Scan(&p.ID, &p.Name, &p.Characteristics, &p.Price, &p.Availability); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
