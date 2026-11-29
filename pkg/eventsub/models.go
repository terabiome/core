package eventsub

import (
	"time"
)

const (
	defaultDrainIdle = 2 * time.Second
	drainDoneTimeout = 5 * time.Second
)

type DrainResult struct {
	Drained    int64
	Terminated int64
	Failed     int64
}
