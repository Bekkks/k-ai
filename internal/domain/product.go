package domain

// Product — сущность товара (ядро, без зависимостей от БД или внешних сервисов).
type Product struct {
	ID          int    `json:"id"`
	ProductID   string `json:"product_id"`   // внешний ID из 1С
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Qwt         int    `json:"qwt"`          // количество в наличии
	Price       int    `json:"price,omitempty"` // цена в тенге
}

// ProductInput — входные данные для добавления товара (из HTTP запроса).
type ProductInput struct {
	ProductID   string `json:"product_id"`   // внешний ID из 1С
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Qwt         int    `json:"qwt"`          // количество, может отсутствовать → 0
	Price       int    `json:"price,omitempty"` // цена, может быть 0
}
