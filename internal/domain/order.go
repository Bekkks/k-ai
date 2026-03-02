package domain

import "time"

// Order — заказ клиента.
type Order struct {
	ID              int       `json:"id"`
	CustomerName    string    `json:"customer_name"`
	CustomerPhone   string    `json:"customer_phone"`
	PaymentMethod   string    `json:"payment_method"` // "каспи" или "наличные"
	DeliveryAddress string    `json:"delivery_address"` // может быть "Самовывоз"
	PharmacyAddress string    `json:"pharmacy_address"`
	PharmacyPhone   string    `json:"pharmacy_phone"`
	TotalAmount     int       `json:"total_amount"` // сумма в тенге
	Items           string    `json:"items"`        // JSON строка со списком товаров
	CreatedAt       time.Time `json:"created_at"`
}

// OrderItem — товар в заказе.
type OrderItem struct {
	ProductName string `json:"product_name"`
	Price       int    `json:"price"`
	Quantity    int    `json:"quantity,omitempty"`
}

// OrderInput — входные данные для создания заказа (из tool call).
type OrderInput struct {
	CustomerName    string      `json:"customer_name"`
	CustomerPhone   string      `json:"customer_phone"`
	PaymentMethod   string      `json:"payment_method"`
	DeliveryAddress string      `json:"delivery_address"`
	PharmacyAddress string      `json:"pharmacy_address"`
	PharmacyPhone   string      `json:"pharmacy_phone"`
	TotalAmount     int         `json:"total_amount"`
	Items           []OrderItem `json:"items"`
}
