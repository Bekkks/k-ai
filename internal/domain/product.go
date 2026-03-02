package domain

// Product — сущность товара (ядро, без зависимостей от БД или внешних сервисов).
type Product struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// ProductInput — входные данные для добавления товара (из HTTP запроса).
type ProductInput struct {
	ProductID string `json:"Product_id"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	Phone     string `json:"phone,omitempty"` // телефон аптеки (опционально)
	Price     string `json:"price"`           // может быть null/0
	Qwt       int    `json:"qwt"`             // количество, может отсутствовать → 0
}
