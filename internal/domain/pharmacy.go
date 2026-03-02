package domain

// Pharmacy — сущность аптеки (ядро, без зависимостей от БД или внешних сервисов).
type Pharmacy struct {
	ID      int    `json:"id"`
	Address string `json:"address"`
	Phone   string `json:"phone,omitempty"`
}
