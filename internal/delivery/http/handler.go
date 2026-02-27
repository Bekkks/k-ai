package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"k_ai-one/internal/domain"
	"k_ai-one/internal/app"
)

// ProductHandler обрабатывает HTTP для товаров и чата.
type ProductHandler struct {
	AddProducts *app.AddProductsUseCase
	Chat        *app.ChatUseCase
}

// HandleProducts — POST /products: тело { "products": [ { "id", "name", "characteristics?", "price", "availability" } ] }.
func (h *ProductHandler) HandleProducts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Products []*domain.Product `json:"products"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if len(input.Products) == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	for _, p := range input.Products {
		if p == nil || p.ID == "" || p.Name == "" || p.Availability < 0 {
			http.Error(w, "product: id, name and availability (>=0) required", http.StatusBadRequest)
			return
		}
		// нормализуем пустые характеристики
		p.Characteristics = strings.TrimSpace(p.Characteristics)
	}
	if err := h.AddProducts.AddProducts(r.Context(), input.Products); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// HandleChat — POST /chat: тело { "message": "..." }, ответ { "reply": "..." }.
func (h *ProductHandler) HandleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Message == "" {
		http.Error(w, "message required", http.StatusBadRequest)
		return
	}
	reply, err := h.Chat.Chat(r.Context(), req.Message)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]string{"reply": reply})
}
