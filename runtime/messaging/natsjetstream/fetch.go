package natsjetstream

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/terabiome/core/runtime/messaging"
)

type FetchOptions struct {
	Stream        string
	Subject       string
	Durable       string
	AckWait       time.Duration
	MaxDeliver    int
	MaxAckPending int
	Override      bool
}

type Fetcher struct {
	consumer jetstream.Consumer
}

func (c *Client) NewFetcher(ctx context.Context, opts FetchOptions) (*Fetcher, error) {
	if opts.Stream == "" {
		return nil, errors.New("natsjetstream: empty stream")
	}
	if opts.Subject == "" {
		return nil, errors.New("natsjetstream: empty subject")
	}
	if opts.Durable == "" {
		return nil, errors.New("natsjetstream: empty durable")
	}

	js, err := c.jetstream()
	if err != nil {
		return nil, err
	}

	config, subscribeOptions, err := buildConsumerConfig(messaging.Source{
		Stream:  opts.Stream,
		Subject: opts.Subject,
		Options: SubscribeOptions{
			Durable:       opts.Durable,
			AckWait:       opts.AckWait,
			MaxDeliver:    opts.MaxDeliver,
			MaxAckPending: opts.MaxAckPending,
			Override:      opts.Override,
		},
	})
	if err != nil {
		return nil, err
	}

	stream, err := js.Stream(ctx, opts.Stream)
	if err != nil {
		return nil, fmt.Errorf("failed to access stream %s: %w", opts.Stream, err)
	}

	consumer, err := ensureConsumer(ctx, stream, config, subscribeOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize consumer for %s: %w", opts.Subject, err)
	}

	return &Fetcher{consumer: consumer}, nil
}

func (f *Fetcher) Fetch(
	ctx context.Context,
	batch int,
	wait time.Duration,
) ([]messaging.Message, error) {
	if batch <= 0 {
		return nil, errors.New("natsjetstream: batch must be > 0")
	}
	if wait <= 0 {
		return nil, errors.New("natsjetstream: wait must be > 0")
	}

	fetchCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	result, err := f.consumer.Fetch(batch, jetstream.FetchContext(fetchCtx))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch messages: %w", err)
	}

	messages := make([]messaging.Message, 0, batch)
	for msg := range result.Messages() {
		messages = append(messages, Message{Raw: msg})
	}

	if ctx.Err() != nil {
		return messages, ctx.Err()
	}

	err = result.Error()
	switch {
	case err == nil,
		errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, nats.ErrTimeout),
		errors.Is(err, jetstream.ErrNoMessages):
		return messages, nil
	default:
		return messages, fmt.Errorf("failed to fetch messages: %w", err)
	}
}
