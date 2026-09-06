package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"wallet-api/internal/handler"
	"wallet-api/internal/repository"
	"wallet-api/internal/service"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	repo := repository.NewInMemoryWalletRepository()
	svc := service.NewWalletService(repo)
	h := handler.NewWalletHandler(svc)

	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	log.Printf("wallet-api listening on :%s", port)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
