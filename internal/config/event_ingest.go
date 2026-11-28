package config

import (
	"log"
	"strconv"
	"time"
)

type EventIngestConfig struct {
	Stream        string
	Subject       string
	Durable       string
	BatchSize     int
	FetchWait     time.Duration
	AckWait       time.Duration
	MaxDeliver    int
	MaxAckPending int
}

func NewEventIngestConfig() EventIngestConfig {
	cfg := EventIngestConfig{
		Stream:     loadString("EVENT_INGEST_STREAM", ""),
		Subject:    loadString("EVENT_INGEST_SUBJECT", ""),
		Durable:    loadString("EVENT_INGEST_DURABLE", "api-event-ingest"),
		BatchSize:  loadPositiveInt("EVENT_INGEST_BATCH_SIZE", 256),
		FetchWait:  loadPositiveDuration("EVENT_INGEST_FETCH_WAIT", 2*time.Second),
		AckWait:    loadPositiveDuration("EVENT_INGEST_ACK_WAIT", 30*time.Second),
		MaxDeliver: loadInt("EVENT_INGEST_MAX_DELIVER", -1),
	}
	cfg.MaxAckPending = loadInt("EVENT_INGEST_MAX_ACK_PENDING", 0)
	if cfg.MaxAckPending < 0 {
		log.Fatalf("failed to load EVENT_INGEST_MAX_ACK_PENDING: must be >= 0\n")
	}
	if cfg.MaxAckPending > 0 && cfg.MaxAckPending < cfg.BatchSize {
		log.Fatalf(
			"failed to load EVENT_INGEST_MAX_ACK_PENDING: must be >= EVENT_INGEST_BATCH_SIZE (%d)\n",
			cfg.BatchSize,
		)
	}
	return cfg
}

func loadString(key string, fallback string) string {
	raw := loadEnv[string](key, false)
	if raw == "" {
		return fallback
	}
	return raw
}

func loadInt(key string, fallback int) int {
	raw := loadEnv[string](key, false)
	if raw == "" {
		return fallback
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		log.Fatalf("failed to load %s: failed to cast to int: %v\n", key, err)
	}
	return value
}
