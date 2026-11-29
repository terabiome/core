package eventsub

import (
	"time"
)

type Config struct {
	Stream        string
	Subject       string
	Durable       string
	Ephemeral     bool
	AckWait       time.Duration
	MaxDeliver    int
	MaxAckPending int
	DrainIdle     time.Duration
}
