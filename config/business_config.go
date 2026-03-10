package config

import (
	"log"
	"os"
	"strconv"
	"strings"
)

// BusinessConfig — бизнес-конфигурация магазина (универсальная для разных магазинов).
type BusinessConfig struct {
	// Брендинг
	StoreName string
	StoreType string // "food", "pharmacy", "shop"

	// Бизнес-правила
	MinOrderAmount int
	PaymentMethods []string

	// Рабочие часы
	WorkingHours struct {
		WeekdaysStart int  // час начала работы в будни (9)
		WeekdaysEnd   int  // час окончания работы в будни (18)
		WeekendsOpen  bool // работают ли выходные
	}

	// Доставка
	Delivery struct {
		City           string
		FreeFromAmount int // бесплатная доставка от суммы
		DaysInAdvance  int // заказы за N дней до доставки
	}

	// Коды для WhatsApp
	ConfirmationCode string // код подтверждения заказа (V5R2Sn15n4)
	ButtonCode       string // код для кнопок меню (Pjhu34FS)

	// Контакты
	SupportPhone     string
	SupportWhatsApp  string
}

// LoadBusinessConfig загружает бизнес-конфигурацию из переменных окружения.
func LoadBusinessConfig() BusinessConfig {
	cfg := BusinessConfig{
		StoreName: getEnv("STORE_NAME", "Burabay Food"),
		StoreType: getEnv("STORE_TYPE", "food"),

		MinOrderAmount: getEnvInt("MIN_ORDER_AMOUNT", 15000),
		PaymentMethods: parsePaymentMethods(getEnv("PAYMENT_METHODS", "каспи,наличные")),

		ConfirmationCode: getEnv("CONFIRMATION_CODE", "V5R2Sn15n4"),
		ButtonCode:       getEnv("BUTTON_CODE", "Pjhu34FS"),

		SupportPhone:    getEnv("SUPPORT_PHONE", ""),
		SupportWhatsApp: getEnv("SUPPORT_WHATSAPP", ""),
	}

	// Рабочие часы
	cfg.WorkingHours.WeekdaysStart = getEnvInt("WORKING_HOURS_START", 9)
	cfg.WorkingHours.WeekdaysEnd = getEnvInt("WORKING_HOURS_END", 18)
	cfg.WorkingHours.WeekendsOpen = getEnvBool("WEEKENDS_OPEN", false)

	// Доставка
	cfg.Delivery.City = getEnv("DELIVERY_CITY", "Астана")
	cfg.Delivery.FreeFromAmount = getEnvInt("DELIVERY_FREE_FROM", 15000)
	cfg.Delivery.DaysInAdvance = getEnvInt("DELIVERY_DAYS_IN_ADVANCE", 1)

	return cfg
}

// getEnv получает переменную окружения или возвращает значение по умолчанию.
func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

// getEnvInt получает переменную окружения как int или возвращает значение по умолчанию.
func getEnvInt(key string, defaultValue int) int {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	intValue, err := strconv.Atoi(value)
	if err != nil {
		log.Printf("Warning: invalid integer value for %s: %s, using default: %d", key, value, defaultValue)
		return defaultValue
	}
	return intValue
}

// getEnvBool получает переменную окружения как bool или возвращает значение по умолчанию.
func getEnvBool(key string, defaultValue bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "true" || value == "1" || value == "yes"
}

// parsePaymentMethods парсит строку методов оплаты через запятую.
func parsePaymentMethods(s string) []string {
	if s == "" {
		return []string{"каспи", "наличные"}
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	if len(result) == 0 {
		return []string{"каспи", "наличные"}
	}
	return result
}
