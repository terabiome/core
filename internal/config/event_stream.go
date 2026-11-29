package config

import (
	"log"
	"strings"
	"time"
)

const (
	defaultEventStream  = "DISPATCH_EVENTS"
	defaultEventSubject = "dispatch.events"
)

type EventStreamConfig struct {
	Name      string
	Subject   string
	Retention time.Duration
	Storage   string
	Replicas  int
}

func NewEventStreamConfig() EventStreamConfig {
	cfg := EventStreamConfig{
		Name:      loadString("EVENT_STREAM", defaultEventStream),
		Subject:   loadString("EVENT_SUBJECT", defaultEventSubject),
		Retention: loadPositiveDuration("EVENT_STREAM_RETENTION", 7*24*time.Hour),
		Storage:   strings.ToLower(loadString("EVENT_STREAM_STORAGE", "file")),
		Replicas:  loadPositiveInt("EVENT_STREAM_REPLICAS", 1),
	}

	if cfg.Storage != "file" && cfg.Storage != "memory" {
		log.Fatalf("failed to load EVENT_STREAM_STORAGE: must be file or memory\n")
	}
	if cfg.Replicas > 5 {
		log.Fatalf("failed to load EVENT_STREAM_REPLICAS: must be <= 5\n")
	}
	return cfg
}
