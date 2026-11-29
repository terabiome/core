package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	eventcontracts "github.com/terabiome/core/pkg/contracts/events"
	"github.com/terabiome/core/pkg/eventsub"
	"github.com/terabiome/core/pkg/logging"
	"github.com/terabiome/core/pkg/messaging"
	"github.com/terabiome/core/pkg/messaging/natsjetstream"
)

const eventsubSubcommand subcommand = "eventsub"

type eventsubCLIInput struct {
	NATSURL       string `validate:"required"`
	Stream        string `validate:"required"`
	Subject       string `validate:"required"`
	Durable       string
	AckWait       time.Duration `validate:"min=0"`
	MaxDeliver    int           `validate:"min=0"`
	MaxAckPending int           `validate:"min=0"`
	Drain         bool
	DrainIdle     time.Duration `validate:"min=0"`
	Force         bool
}

func validateEventsubInput(input eventsubCLIInput, ingestDurable string) error {
	if !input.Drain && input.Durable == "" {
		return errors.New("eventsub: -durable is required unless -drain is set")
	}
	if input.Drain && input.DrainIdle <= 0 {
		return errors.New("eventsub: -drain-idle must be positive")
	}
	if input.Durable != "" && input.Durable == ingestDurable && !input.Force {
		return fmt.Errorf(
			"eventsub: -durable %q is the ingest durable; pass -force to target it",
			input.Durable,
		)
	}
	return nil
}

func processEventsubSubcommand(ctx context.Context, input eventsubCLIInput) error {
	logger := logging.GetGlobalSlogger()
	client := natsjetstream.New(natsjetstream.Config{URL: input.NATSURL}, logger)
	defer client.Close()

	cfg := eventsub.Config{
		Stream:        input.Stream,
		Subject:       input.Subject,
		Durable:       input.Durable,
		Ephemeral:     input.Drain && input.Durable == "",
		AckWait:       input.AckWait,
		MaxDeliver:    input.MaxDeliver,
		MaxAckPending: input.MaxAckPending,
		DrainIdle:     input.DrainIdle,
	}

	handler := func(ctx context.Context, event eventcontracts.DispatchEvent, metadata messaging.Metadata) error {
		logger.InfoContext(ctx, "event received",
			"event_id", event.EventID,
			"event_type", event.Type,
			"dispatch_uuid", event.DispatchUUID,
			"stream", metadata.Stream,
			"stream_sequence", metadata.StreamSequence,
			"consumer", metadata.Consumer,
			"consumer_sequence", metadata.ConsumerSequence,
			"num_delivered", metadata.NumDelivered,
			"num_pending", metadata.NumPending,
			"stored_at", metadata.Timestamp,
		)
		return nil
	}

	if input.Drain {
		logger.InfoContext(ctx, "eventsub draining",
			"stream", input.Stream,
			"subject", input.Subject,
			"durable", input.Durable,
			"ephemeral", cfg.Ephemeral,
			"drain_idle", cfg.DrainIdle,
		)
		result, err := eventsub.Drain(ctx, client, cfg, handler)
		if err != nil {
			return fmt.Errorf("failed to drain lifecycle events: %w", err)
		}
		logger.InfoContext(ctx, "eventsub drain complete",
			"drained", result.Drained,
			"terminated", result.Terminated,
			"failed", result.Failed,
			"stream", input.Stream,
			"subject", input.Subject,
			"durable", input.Durable,
			"ephemeral", cfg.Ephemeral,
		)
		return result.Err()
	}

	subscription, err := eventsub.Subscribe(ctx, client, cfg, handler)
	if err != nil {
		return fmt.Errorf("failed to subscribe to lifecycle events: %w", err)
	}

	logger.InfoContext(ctx, "eventsub running",
		"stream", input.Stream,
		"subject", input.Subject,
		"durable", input.Durable,
	)

	<-ctx.Done()
	subscription.Drain()
	select {
	case <-subscription.Done():
	case <-time.After(5 * time.Second):
		logger.Warn("eventsub drain timed out")
		subscription.Stop()
	}
	return nil
}
