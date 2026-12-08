package redis

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync"

	"github.com/redis/go-redis/v9"
)

var (
	client *redis.Client
	once   sync.Once
)

type Config struct {
	Host     string
	Port     string
	Password string
	DB       int
}

func GetConfigFromEnv() Config {
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "127.0.0.1"
	}

	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}

	password := os.Getenv("REDIS_PASSWORD")

	db := 0
	if dbStr := os.Getenv("REDIS_DB"); dbStr != "" {
		db, _ = strconv.Atoi(dbStr)
	}

	return Config{
		Host:     host,
		Port:     port,
		Password: password,
		DB:       db,
	}
}

func OptionsFromEnv() *redis.Options {
	cfg := GetConfigFromEnv()
	return &redis.Options{
		Addr:     fmt.Sprintf("%s:%s", cfg.Host, cfg.Port),
		Password: cfg.Password,
		DB:       cfg.DB,
	}
}

func NewClient(cfg Config) (*redis.Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", cfg.Host, cfg.Port),
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to redis: %w", err)
	}

	return rdb, nil
}

func GetClient() (*redis.Client, error) {
	var initErr error
	once.Do(func() {
		cfg := GetConfigFromEnv()
		client, initErr = NewClient(cfg)
	})
	return client, initErr
}

func MustGetClient() *redis.Client {
	rdb, err := GetClient()
	if err != nil {
		panic(err)
	}
	return rdb
}
