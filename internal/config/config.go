package config

import "os"

type Config struct {
	HTTPAddr string
	DBDSN    string
}

func Load() Config {
	addr := getenv("HTTP_ADDR", ":8080")
	dsn := getenv("DB_DSN", "host=postgres port=5432 user=app password=app dbname=app sslmode=disable")
	return Config{HTTPAddr: addr, DBDSN: dsn}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
