package domain

// ProductSearchResult — результат поиска товара с информацией об аптеках, где он есть в наличии.
type ProductSearchResult struct {
	ProductID int                        `json:"product_id"`
	Name      string                     `json:"name"`
	Pharmacies []*PharmacyWithProduct    `json:"pharmacies"`
}

// PharmacyWithProduct — информация об аптеке с данными о товаре (цена, количество).
type PharmacyWithProduct struct {
	PharmacyID int    `json:"pharmacy_id"`
	Address    string `json:"address"`
	Phone      string `json:"phone,omitempty"`
	Price      int    `json:"price"`
	Qwt        int    `json:"qwt"`
}
