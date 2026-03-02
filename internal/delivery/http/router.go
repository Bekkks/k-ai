package http

import "net/http"

// Register регистрирует маршруты на mux (если nil — используется http.DefaultServeMux).
func Register(mux *http.ServeMux, h *ProductHandler) {
	if mux == nil {
		mux = http.DefaultServeMux
	}
	// Старые эндпоинты (для обратной совместимости)
	mux.HandleFunc("/products", h.HandleProducts)
	mux.HandleFunc("/chat", h.HandleChat)
	
	// Новые API v1 эндпоинты (совместимость с 1С)
	mux.HandleFunc("/api/v1/ask_llm", h.HandleAskLLM)
	mux.HandleFunc("/api/v1/update_DB", h.HandleUpdateDB)
	mux.HandleFunc("/api/v1/update_pharmacy_phones_numbers", h.HandleUpdatePharmacyPhones)
}
