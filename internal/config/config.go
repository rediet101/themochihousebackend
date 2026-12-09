package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds application environment configuration.
type Config struct {
	Port                string
	GinMode             string
	DatabaseURL         string
	JWTSecret           string
	JWTExpiresHours     int
	FrontendOrigin      string
	CloudinaryCloudName string
	CloudinaryAPIKey    string
	CloudinaryAPISecret string
	ChapaPublicKey      string
	ChapaSecretKey      string
	ChapaBaseURL        string
	ChapaCallbackURL    string
	ChapaReturnURL      string
}

// Load reads environment variables (with .env fallback) into Config.
func Load() *Config {
	_ = godotenv.Load()

	expHours, err := strconv.Atoi(getEnv("JWT_EXPIRES_HOURS", "72"))
	if err != nil {
		expHours = 72
	}

	cfg := &Config{
		Port:                getEnv("PORT", "8080"),
		GinMode:             getEnv("GIN_MODE", "debug"),
		DatabaseURL:         getFirstEnv([]string{"DATABASE_URL", "INTERNAL_DATABASE_URL", "POSTGRES_URL"}, "postgres://postgres:postgres@localhost:5432/mochi_house?sslmode=disable"),
		JWTSecret:           getEnv("JWT_SECRET", "dev-mochi-house-secret"),
		JWTExpiresHours:     expHours,
		FrontendOrigin:      getEnv("FRONTEND_ORIGIN", "http://localhost:5173"),
		CloudinaryCloudName: os.Getenv("CLOUDINARY_CLOUD_NAME"),
		CloudinaryAPIKey:    os.Getenv("CLOUDINARY_API_KEY"),
		CloudinaryAPISecret: os.Getenv("CLOUDINARY_API_SECRET"),
		ChapaPublicKey:      os.Getenv("CHAPA_PUBLIC_KEY"),
		ChapaSecretKey:      os.Getenv("CHAPA_SECRET_KEY"),
		ChapaBaseURL:        getEnv("CHAPA_BASE_URL", "https://api.chapa.co/v1"),
		ChapaCallbackURL:    getEnv("CHAPA_CALLBACK_URL", "http://localhost:8080/api/v1/payments/chapa/callback"),
		ChapaReturnURL:      getEnv("CHAPA_RETURN_URL", "http://localhost:5173/checkout/success"),
	}

	if cfg.JWTSecret == "dev-mochi-house-secret" {
		log.Println("WARNING: using default JWT_SECRET; set JWT_SECRET in .env for production")
	}
	if os.Getenv("DATABASE_URL") == "" && os.Getenv("INTERNAL_DATABASE_URL") == "" && os.Getenv("POSTGRES_URL") == "" {
		log.Println("WARNING: DATABASE_URL is not set; falling back to localhost PostgreSQL")
	}

	return cfg
}

func getFirstEnv(keys []string, fallback string) string {
	for _, k := range keys {
		if val := os.Getenv(k); val != "" {
			return val
		}
	}
	return fallback
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
