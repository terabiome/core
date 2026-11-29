package eventsub

import (
	"fmt"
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

func (r DrainResult) Err() error {
	if r.Failed > 0 {
		return fmt.Errorf("eventsub: %d message(s) failed acknowledgement", r.Failed)
	}
	return nil
}
