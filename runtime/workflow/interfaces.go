package workflow

import (
	"context"

	"github.com/terabiome/core/runtime/operations"
)

type Registry interface {
	Get(name string) (operations.Operation, error)
}

// EventHandler is called from sequence goroutines and must be safe for concurrent use.
type EventHandler interface {
	Handle(ctx context.Context, event Event) error
}
