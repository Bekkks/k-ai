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

// HandleProducts — POST /products: тело { "Products": [ { "Product_id", "name", "address", "phone" (опционально), "price" (string, может быть null/0), "qwt" (может отсутствовать → 0) } ] }.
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
		if p == nil || p.ProductID == "" || p.Name == "" || p.Address == "" {
			http.Error(w, "product: Product_id, name and address required", http.StatusBadRequest)
			return
		}
		// нормализуем поля
		p.ProductID = strings.TrimSpace(p.ProductID)
		p.Name = strings.TrimSpace(p.Name)
		p.Address = strings.TrimSpace(p.Address)
		p.Phone = strings.TrimSpace(p.Phone)
		p.Price = strings.TrimSpace(p.Price)
		// qwt по умолчанию 0, если не указан
		if p.Qwt < 0 {
			p.Qwt = 0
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

// HandleUpdateDB — POST /api/v1/update_DB: тело { "Products": [ { "name", "address", "price", "qwt" } ] }.
// Возвращает {"status_code": 202, "message": "...", "details": {...}}
func (h *ProductHandler) HandleUpdateDB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	
	var input struct {
		Products []map[string]interface{} `json:"Products"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	
	if input.Products == nil {
		errorResponse(w, http.StatusNotFound, "Invalid JSON body")
		return
	}
	
	if len(input.Products) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status_code": 202,
			"message":     "Total updated: 0",
			"details": map[string]int{
				"products_created":           0,
				"pharmacies_created":          0,
				"pharmacy_products_inserted":  0,
				"skipped_invalid_qwt":          0,
			},
		})
		return
	}
	
	// Конвертируем в domain.ProductInput с обработкой qwt
	var products []*domain.ProductInput
	var skippedInvalidQwt int
	
	for _, pMap := range input.Products {
		// Извлекаем поля
		name, _ := pMap["name"].(string)
		address, _ := pMap["address"].(string)
		phone, _ := pMap["phone"].(string)
		
		// Обработка price
		var priceStr string
		if price, ok := pMap["price"].(string); ok {
			priceStr = price
		} else if price, ok := pMap["price"].(float64); ok {
			priceStr = fmt.Sprintf("%.0f", price)
		} else if pMap["price"] == nil {
			priceStr = "0"
		}
		
		// Обработка qwt
		qwt, isValid := parseQwtFromMap(pMap["qwt"])
		if !isValid {
			skippedInvalidQwt++
			log.Printf("Skipping product %s at %s: invalid qwt", name, address)
			continue
		}
		
		// Валидация обязательных полей
		name = strings.TrimSpace(name)
		address = strings.TrimSpace(address)
		if name == "" || address == "" {
			skippedInvalidQwt++
			log.Printf("Skipping product: missing name or address")
			continue
		}
		
		// Product_id опциональный, но если есть - используем
		productID, _ := pMap["Product_id"].(string)
		if productID == "" {
			// Генерируем временный ID если нет
			productID = uuid.New().String()
		}
		
		products = append(products, &domain.ProductInput{
			ProductID: productID,
			Name:      name,
			Address:   address,
			Phone:     strings.TrimSpace(phone),
			Price:     priceStr,
			Qwt:       qwt,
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
				"message":     fmt.Sprintf("Total updated: %d (с ошибками)", result.PharmacyProductsInserted),
				"details": map[string]interface{}{
					"products_created":           result.ProductsCreated,
					"pharmacies_created":          result.PharmaciesCreated,
					"pharmacy_products_inserted": result.PharmacyProductsInserted,
					"failed_products":            result.FailedProducts,
					"skipped_invalid_qwt":        skippedInvalidQwt,
					"errors":                    result.FailedDetails,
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
		"products_created":           result.ProductsCreated,
		"pharmacies_created":          result.PharmaciesCreated,
		"pharmacy_products_inserted": result.PharmacyProductsInserted,
		"skipped_invalid_qwt":        skippedInvalidQwt,
	}
	
	// Добавляем информацию об ошибках, если есть
	if result.FailedProducts > 0 {
		responseDetails["failed_products"] = result.FailedProducts
		responseDetails["errors"] = result.FailedDetails
	}
	
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status_code": 202,
		"message":     fmt.Sprintf("Total updated: %d", result.PharmacyProductsInserted),
		"details":      responseDetails,
	})
}

// HandleUpdatePharmacyPhones — POST /api/v1/update_pharmacy_phones_numbers: тело { "адрес": "телефон", ... }.
func (h *ProductHandler) HandleUpdatePharmacyPhones(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	
	var phones map[string]string
	if err := json.NewDecoder(r.Body).Decode(&phones); err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	
	// Пустой список - валидный случай, возвращаем 200 OK
	if len(phones) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status_code": 200,
			"message":     "No phone numbers to update",
		})
		return
	}
	
	if err := h.ProductRepo.UpdatePharmacyPhones(r.Context(), phones); err != nil {
		log.Printf("Error updating pharmacy phones: %v", err)
		errorResponse(w, http.StatusInternalServerError, "Failed to update pharmacy phone numbers")
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status_code": 200,
		"message":     "Pharmacy phone numbers updated successfully",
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
