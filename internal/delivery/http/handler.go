package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"k_ai-one/internal/domain"
	"k_ai-one/internal/app"
)

// ProductHandler обрабатывает HTTP для товаров и чата.
type ProductHandler struct {
	AddProducts *app.AddProductsUseCase
	Chat        *app.ChatUseCase
	ProductRepo app.ProductRepository
}

// errorResponse возвращает JSON ошибку в формате {"detail": "..."}
func errorResponse(w http.ResponseWriter, statusCode int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(map[string]string{"detail": message})
}

// HandleProducts — POST /products: тело { "Products": [ { "product_id", "name", "description" (опционально), "price" (int), "qwt" (int) } ] }.
func (h *ProductHandler) HandleProducts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Products []*domain.ProductInput `json:"Products"`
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
		if p == nil || p.Name == "" {
			http.Error(w, "product: name required", http.StatusBadRequest)
			return
		}
		// нормализуем поля
		p.ProductID = strings.TrimSpace(p.ProductID)
		p.Name = strings.TrimSpace(p.Name)
		p.Description = strings.TrimSpace(p.Description)
		// qwt по умолчанию 0, если не указан
		if p.Qwt < 0 {
			p.Qwt = 0
		}
		// price не может быть отрицательным
		if p.Price < 0 {
			p.Price = 0
		}
	}
	result, err := h.AddProducts.AddProducts(r.Context(), input.Products)
	if err != nil {
		// Если есть частичная статистика, возвращаем её
		if result != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusPartialContent)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error":   err.Error(),
				"details": result,
			})
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// HandleChat — POST /chat: тело { "message": "...", "thread_id" (опционально) }, ответ { "reply": "...", "thread_id": "..." }.
func (h *ProductHandler) HandleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Message  string `json:"message"`
		ThreadID string `json:"thread_id,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Message == "" {
		http.Error(w, "message required", http.StatusBadRequest)
		return
	}
	
	// Генерируем thread_id, если не передан
	threadID := req.ThreadID
	if threadID == "" {
		threadID = uuid.New().String()
	}
	
	reply, err := h.Chat.Chat(r.Context(), threadID, req.Message)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"reply":     reply,
		"thread_id": threadID,
	})
}

// HandleAskLLM — POST /api/v1/ask_llm: тело { "user_input": "...", "thread_id" (опционально) }, ответ { "answer": "...", "thread_id": "..." }.
func (h *ProductHandler) HandleAskLLM(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	
	var req struct {
		UserInput string `json:"user_input"`
		ThreadID  string `json:"thread_id,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if req.UserInput == "" {
		errorResponse(w, http.StatusBadRequest, "user_input is required")
		return
	}
	
	// Генерируем thread_id, если не передан
	threadID := req.ThreadID
	if threadID == "" {
		threadID = uuid.New().String()
	}
	
	answer, err := h.Chat.Chat(r.Context(), threadID, req.UserInput)
	if err != nil {
		log.Printf("Error in chat: %v", err)
		errorResponse(w, http.StatusInternalServerError, "Unexpected response format from agent")
		return
	}
	
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"answer":    answer,
		"thread_id": threadID,
	})
}

// HandleUpdateDB — POST /api/v1/update_DB: тело { "products": [ { "product_id", "name", "description", "price", "qwt" } ] }.
// Возвращает {"status_code": 202, "message": "...", "details": {...}}
func (h *ProductHandler) HandleUpdateDB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	
	var input struct {
		Products []map[string]interface{} `json:"products"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	
	if input.Products == nil {
		errorResponse(w, http.StatusBadRequest, "Invalid JSON body: missing 'products' field")
		return
	}
	
	if len(input.Products) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status_code": 202,
			"message":     "Total updated: 0",
			"details": map[string]int{
				"products_created": 0,
				"products_updated": 0,
				"failed_products":  0,
			},
		})
		return
	}
	
	// Конвертируем в domain.ProductInput
	var products []*domain.ProductInput
	
	for _, pMap := range input.Products {
		// Извлекаем поля
		name, _ := pMap["name"].(string)
		productID, _ := pMap["product_id"].(string)
		description, _ := pMap["description"].(string)
		
		// Обработка price
		var price int
		if priceVal, ok := pMap["price"].(float64); ok {
			price = int(priceVal)
		} else if priceVal, ok := pMap["price"].(int); ok {
			price = priceVal
		}
		
		// Обработка qwt
		var qwt int
		if qwtVal, ok := pMap["qwt"].(float64); ok {
			qwt = int(qwtVal)
		} else if qwtVal, ok := pMap["qwt"].(int); ok {
			qwt = qwtVal
		}
		
		// Валидация обязательных полей
		name = strings.TrimSpace(name)
		if name == "" {
			log.Printf("Skipping product: missing name")
			continue
		}
		
		// qwt не может быть отрицательным
		if qwt < 0 {
			log.Printf("Skipping product %s: invalid qwt (%d)", name, qwt)
			continue
		}
		
		products = append(products, &domain.ProductInput{
			ProductID:   strings.TrimSpace(productID),
			Name:        name,
			Description: strings.TrimSpace(description),
			Price:       price,
			Qwt:         qwt,
		})
	}
	
	// Сохраняем товары (увеличиваем таймаут для больших батчей)
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute*30) // 30 минут для больших батчей
	defer cancel()
	
	result, err := h.AddProducts.AddProducts(ctx, products)
	if err != nil {
		log.Printf("Error adding products: %v", err)
		// Даже при ошибке возвращаем частичную статистику
		if result != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status_code": 202,
				"message":     fmt.Sprintf("Total processed: %d (с ошибками)", result.ProductsCreated+result.ProductsUpdated),
				"details": map[string]interface{}{
					"products_created": result.ProductsCreated,
					"products_updated": result.ProductsUpdated,
					"failed_products":  result.FailedProducts,
					"errors":          result.FailedDetails,
				},
			})
			return
		}
		errorResponse(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	
	// Используем реальную статистику из результата
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	responseDetails := map[string]interface{}{
		"products_created": result.ProductsCreated,
		"products_updated": result.ProductsUpdated,
		"failed_products":  result.FailedProducts,
	}
	
	// Добавляем информацию об ошибках, если есть
	if result.FailedProducts > 0 {
		responseDetails["errors"] = result.FailedDetails
	}
	
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status_code": 202,
		"message":     fmt.Sprintf("Total processed: %d", result.ProductsCreated+result.ProductsUpdated),
		"details":      responseDetails,
	})
}


// parseQwtFromMap парсит qwt из map[string]interface{} (из JSON).
func parseQwtFromMap(qwt interface{}) (int, bool) {
	if qwt == nil {
		return 0, true // null → 0, валидно
	}
	
	switch v := qwt.(type) {
	case int:
		if v < 0 {
			return 0, false
		}
		return v, true
	case float64:
		// JSON числа приходят как float64
		if v < 0 {
			return 0, false
		}
		return int(v), true
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return 0, true
		}
		qwtInt, err := strconv.Atoi(v)
		if err != nil {
			return 0, false
		}
		if qwtInt < 0 {
			return 0, false
		}
		return qwtInt, true
	default:
		return 0, false
	}
}
