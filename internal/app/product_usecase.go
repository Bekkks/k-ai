package app

import (
	"context"
	"strings"

	"k_ai-one/internal/domain"
)

// AddProductsUseCase добавляет товары в каталог (строит эмбеддинг по name + characteristics и сохраняет).
type AddProductsUseCase struct {
	Repo     ProductRepository
	Embedder Embedder
}

// AddProducts сохраняет список товаров; для каждого считает эмбеддинг и вызывает Repo.Save.
func (u *AddProductsUseCase) AddProducts(ctx context.Context, products []*domain.Product) error {
	for _, p := range products {
		text := strings.TrimSpace(p.Name + " " + p.Characteristics)
		emb, err := u.Embedder.Embed(ctx, text)
		if err != nil {
			return err
		}
		if err := u.Repo.Save(ctx, p, emb); err != nil {
			return err
		}
	}
	return nil
}
