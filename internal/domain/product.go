package domain

// Product — сущность товара (ядро, без зависимостей от БД или внешних сервисов).
type Product struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Characteristics string  `json:"characteristics,omitempty"`
	Price           float64 `json:"price"`
	Availability    int     `json:"availability"`
}
