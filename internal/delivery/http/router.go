package http

import "net/http"

// Register регистрирует маршруты на mux (если nil — используется http.DefaultServeMux).
func Register(mux *http.ServeMux, h *ProductHandler) {
	if mux == nil {
		mux = http.DefaultServeMux
	}
	mux.HandleFunc("/products", h.HandleProducts)
	mux.HandleFunc("/chat", h.HandleChat)
}
