package domain

// ProductSearchResult — результат поиска товара с информацией о наличии и цене.
type ProductSearchResult struct {
	ProductID   int    `json:"product_id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Qwt         int    `json:"qwt"`          // количество в наличии
	Price       int    `json:"price,omitempty"` // цена в тенге
}
