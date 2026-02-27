package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"k_ai-one/config"
	"k_ai-one/internal/app"
	httphandler "k_ai-one/internal/delivery/http"
	"k_ai-one/internal/gateway/openai"
	"k_ai-one/internal/repository/postgres"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	productRepo, err := postgres.NewProductRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("repository: %v", err)
	}
	defer productRepo.Close()

	embedder := openai.NewEmbedder(cfg.OpenAIKey)
	chatGateway := openai.NewChatGateway(cfg.OpenAIKey, cfg.GPTModel)

	addProductsUC := &app.AddProductsUseCase{
		Repo:     productRepo,
		Embedder: embedder,
	}
	chatUC := &app.ChatUseCase{
		ChatGateway: chatGateway,
		Embedder:    embedder,
		ProductRepo: productRepo,
	}

	handler := &httphandler.ProductHandler{
		AddProducts: addProductsUC,
		Chat:        chatUC,
	}

	mux := http.NewServeMux()
	httphandler.Register(mux, handler)

	// Статика фронтенда (папка frontend в корне проекта)
	workDir, _ := os.Getwd()
	frontendDir := filepath.Join(workDir, "frontend")
	if _, err := os.Stat(frontendDir); err == nil {
		mux.Handle("/", http.FileServer(http.Dir(frontendDir)))
		log.Printf("Serving frontend from %s", frontendDir)
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte("Frontend not found: run server from project root (folder 'frontend' missing)."))
		})
	}

	log.Printf("Listening on %s", cfg.Address)
	if err := http.ListenAndServe(cfg.Address, mux); err != nil {
		log.Fatal(err)
	}
}
