package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-migrate/migrate/v4"
	postgresdriver "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"

	"k_ai-one/config"
	"k_ai-one/internal/app"
	httphandler "k_ai-one/internal/delivery/http"
	"k_ai-one/internal/gateway/openai"
	"k_ai-one/internal/logger"
	"k_ai-one/internal/repository/postgres"
)

func runMigrations(databaseURL string) error {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	driver, err := postgresdriver.WithInstance(db, &postgresdriver.Config{})
	if err != nil {
		return err
	}

	workDir, _ := os.Getwd()
	migrationsPath := filepath.Join(workDir, "migrations")
	migrationsPath = "file://" + migrationsPath

	m, err := migrate.NewWithDatabaseInstance(migrationsPath, "postgres", driver)
	if err != nil {
		return err
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return err
	}

	log.Println("Migrations completed successfully")
	return nil
}

func main() {
	cfg := config.Load()
	ctx := context.Background()

	// Инициализируем логирование в файл
	logDir := "logs"
	if err := logger.Init(logDir); err != nil {
		log.Fatalf("failed to initialize logger: %v", err)
	}
	defer logger.Get().Close()
	
	logger.Printf("=== Запуск сервера ===")
	logger.Printf("Инициализация логирования в папку: %s", logDir)

	// Запускаем миграции перед подключением к репозиторию
	if err := runMigrations(cfg.DatabaseURL); err != nil {
		logger.Fatalf("migrations failed: %v", err)
	}

	productRepo, err := postgres.NewProductRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatalf("repository: %v", err)
	}
	defer productRepo.Close()
	logger.Printf("Подключение к базе данных установлено")

	// Создаём ChatRepository (используем тот же pool)
	chatRepo := postgres.NewChatRepository(productRepo.GetPool())
	
	// Создаём OrderRepository (используем тот же pool и productRepo для уменьшения qwt)
	orderRepo := postgres.NewOrderRepository(productRepo.GetPool(), productRepo, cfg.BusinessConfig.MinOrderAmount)

	embedder := openai.NewEmbedder(cfg.OpenAIKey)
	chatGateway := openai.NewChatGateway(cfg.OpenAIKey, cfg.GPTModel)

	addProductsUC := &app.AddProductsUseCase{
		Repo:     productRepo,
		Embedder: embedder,
	}
	chatUC := app.NewChatUseCase(chatGateway, embedder, productRepo, chatRepo, orderRepo, cfg.BusinessConfig)

	// Запускаем периодическую очистку старых диалогов (каждый час)
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			count, err := chatRepo.CleanupOldThreads(ctx)
			if err != nil {
				logger.Printf("Ошибка очистки старых диалогов: %v", err)
			} else if count > 0 {
				logger.Printf("Удалено старых диалогов: %d", count)
			}
		}
	}()

	handler := &httphandler.ProductHandler{
		AddProducts: addProductsUC,
		Chat:        chatUC,
		ProductRepo: productRepo,
	}

	mux := http.NewServeMux()
	
	// Регистрируем API маршруты ПЕРЕД статикой
	httphandler.Register(mux, handler)

	// Статика фронтенда (папка frontend в корне проекта)
	// В Go ServeMux более специфичные маршруты (/chat, /products) имеют приоритет над "/"
	workDir, _ := os.Getwd()
	frontendDir := filepath.Join(workDir, "frontend")
	if _, err := os.Stat(frontendDir); err == nil {
		mux.Handle("/", http.FileServer(http.Dir(frontendDir)))
		logger.Printf("Serving frontend from %s", frontendDir)
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte("Frontend not found: run server from project root (folder 'frontend' missing)."))
		})
	}

	logger.Printf("Listening on %s", cfg.Address)
	if err := http.ListenAndServe(cfg.Address, mux); err != nil {
		logger.Fatalf("Server error: %v", err)
	}
}
