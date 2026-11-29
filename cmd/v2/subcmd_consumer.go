package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/terabiome/core/internal/singletons"
	"github.com/terabiome/core/runtime/consumer"
	"github.com/terabiome/core/runtime/consumer/lifecycle"
	"github.com/terabiome/core/runtime/logging"
	"github.com/terabiome/core/runtime/messaging/natsjetstream"
)

const consumerSubcommand subcommand = "consumer"

type consumerCLIInput struct {
	NATSURL      string        `validate:"required"`
	Stream       string        `validate:"required"`
	Subjects     stringList    `validate:"required,min=1"`
	Concurrency  int           `validate:"min=0"`
	AckWait      time.Duration `validate:"min=0"`
	MaxDeliver   int           `validate:"min=0"`
	Durable      string
	Override     bool
	EventSubject string
}

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(value string) error {
	if value == "" {
		return fmt.Errorf("value cannot be empty")
	}
	*s = append(*s, value)
	return nil
}

func processConsumerSubcommand(ctx context.Context, input consumerCLIInput) error {
	subscriptions := make([]consumer.SubscriptionConfig, 0, len(input.Subjects))
	for i, subject := range input.Subjects {
		options := natsjetstream.SubscribeOptions{
			AckWait:    input.AckWait,
			MaxDeliver: input.MaxDeliver,
			Override:   input.Override,
		}
		if input.Durable != "" {
			options.Durable = input.Durable
			if len(input.Subjects) > 1 {
				options.Durable = fmt.Sprintf("%s_%d", input.Durable, i)
			}
		}

		subscriptions = append(subscriptions, consumer.SubscriptionConfig{
			Stream:  input.Stream,
			Subject: subject,
			Options: options,
		})
	}

	logger := logging.GetGlobalSlogger()
	client := natsjetstream.New(natsjetstream.Config{URL: input.NATSURL}, logger)
	defer client.Close()
	if err := singletons.EnsureEventStream(ctx, client); err != nil {
		return err
	}

	dependencies := &consumer.Dependencies{Consumer: client}
	if input.EventSubject != "" {
		eventHandler, err := lifecycle.NewEventHandler(client, input.EventSubject)
		if err != nil {
			return err
		}
		dependencies.EventHandler = eventHandler
	}

	worker, err := consumer.NewWorker(
		consumer.Config{
			Jetstream:     natsjetstream.Config{URL: input.NATSURL},
			Subscriptions: subscriptions,
			Concurrency:   input.Concurrency,
		},
		dependencies,
		logger,
	)
	if err != nil {
		return err
	}

	if err := worker.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
