package main

import (
	"log"

	"mochi-house/internal/config"
	"mochi-house/internal/repositories"
	"mochi-house/internal/routes"
)

func main() {
	cfg := config.Load()

	db, err := repositories.InitDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to PostgreSQL: %v", err)
	}

	router := routes.SetupRouter(db, cfg)
	log.Printf("Mochi House API listening on :%s", cfg.Port)
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
