package natsjetstream

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

type StreamOptions struct {
	Name     string
	Subjects []string
	MaxAge   time.Duration
	Storage  string
	Replicas int
}

func (c *Client) EnsureStream(ctx context.Context, opts StreamOptions) error {
	if opts.Name == "" {
		return errors.New("natsjetstream: empty stream name")
	}
	if len(opts.Subjects) == 0 {
		return errors.New("natsjetstream: no stream subjects")
	}

	storage, err := parseStorage(opts.Storage)
	if err != nil {
		return err
	}

	replicas := opts.Replicas
	if replicas <= 0 {
		replicas = 1
	}

	js, err := c.jetstream()
	if err != nil {
		return err
	}

	_, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:              opts.Name,
		Subjects:          opts.Subjects,
		Retention:         jetstream.LimitsPolicy,
		MaxAge:            opts.MaxAge,
		Storage:           storage,
		Replicas:          replicas,
		Discard:           jetstream.DiscardOld,
		MaxMsgs:           -1,
		MaxBytes:          -1,
		MaxMsgsPerSubject: -1,
		MaxMsgSize:        -1,
	})
	if err != nil {
		return fmt.Errorf("failed to ensure stream %s: %w", opts.Name, err)
	}
	return nil
}

func parseStorage(value string) (jetstream.StorageType, error) {
	switch strings.ToLower(value) {
	case "", "file":
		return jetstream.FileStorage, nil
	case "memory":
		return jetstream.MemoryStorage, nil
	default:
		return 0, fmt.Errorf("natsjetstream: unsupported stream storage %q", value)
	}
}
