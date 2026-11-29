package eventsub

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	eventcontracts "github.com/terabiome/core/pkg/contracts/events"
	"github.com/terabiome/core/pkg/messaging"
	"github.com/terabiome/core/pkg/messaging/natsjetstream"
)

type Handler func(ctx context.Context, event eventcontracts.DispatchEvent, metadata messaging.Metadata) error

type drainTracker struct {
	drained    atomic.Int64
	terminated atomic.Int64
	failed     atomic.Int64
	caughtUp   chan struct{}
	activity   chan struct{}
}

func newDrainTracker() *drainTracker {
	return &drainTracker{
		caughtUp: make(chan struct{}, 1),
		activity: make(chan struct{}, 1),
	}
}

func (t *drainTracker) observe(message messaging.Message, outcome messaging.Outcome) {
	switch outcome {
	case messaging.OutcomeAck:
		t.drained.Add(1)
	case messaging.OutcomeTerm:
		t.terminated.Add(1)
	case messaging.OutcomeAckFailed:
		t.failed.Add(1)
		return
	default:
		return
	}

	select {
	case t.activity <- struct{}{}:
	default:
	}

	metadata, err := message.Metadata()
	if err != nil {
		return
	}
	if metadata.NumPending == 0 {
		select {
		case t.caughtUp <- struct{}{}:
		default:
		}
	}
}

func (t *drainTracker) result() DrainResult {
	return DrainResult{
		Drained:    t.drained.Load(),
		Terminated: t.terminated.Load(),
		Failed:     t.failed.Load(),
	}
}

func Subscribe(
	ctx context.Context,
	consumer messaging.Consumer,
	cfg Config,
	handler Handler,
) (*messaging.Subscription, error) {
	if handler == nil {
		return nil, errors.New("eventsub: nil handler")
	}
	return consume(ctx, consumer, cfg, processor{handler: handler})
}

func Drain(
	ctx context.Context,
	consumer messaging.Consumer,
	cfg Config,
	handler Handler,
) (DrainResult, error) {
	if handler == nil {
		return DrainResult{}, errors.New("eventsub: nil handler")
	}
	if cfg.DrainIdle <= 0 {
		cfg.DrainIdle = defaultDrainIdle
	}

	tracker := newDrainTracker()

	proc := drainProcessor{
		handler: handler,
		onDelivery: func(
			_ context.Context,
			message messaging.Message,
			outcome messaging.Outcome,
		) {
			tracker.observe(message, outcome)
		},
	}

	subscription, err := consume(ctx, consumer, cfg, proc)
	if err != nil {
		return DrainResult{}, err
	}

	idle := time.NewTimer(cfg.DrainIdle)
	defer idle.Stop()

	waitForDrain(ctx, tracker, idle, cfg.DrainIdle)

	result := tracker.result()

	subscription.Drain()
	done := subscription.Done()
	if done != nil {
		select {
		case <-done:
		case <-time.After(drainDoneTimeout):
			subscription.Stop()
			return result, errors.New("eventsub: drain did not finish in time")
		}
	}

	return result, nil
}

func consume(
	ctx context.Context,
	consumer messaging.Consumer,
	cfg Config,
	proc messaging.Processor[messaging.Message],
) (*messaging.Subscription, error) {
	if consumer == nil {
		return nil, errors.New("eventsub: nil consumer")
	}
	if cfg.Stream == "" {
		return nil, errors.New("eventsub: empty stream")
	}
	if cfg.Subject == "" {
		return nil, errors.New("eventsub: empty subject")
	}
	if cfg.Ephemeral && cfg.Durable != "" {
		return nil, errors.New("eventsub: ephemeral and durable are mutually exclusive")
	}
	if cfg.Durable == "" && !cfg.Ephemeral {
		return nil, errors.New("eventsub: empty durable")
	}

	return consumer.Consume(ctx, messaging.Source{
		Stream:  cfg.Stream,
		Subject: cfg.Subject,
		Options: natsjetstream.SubscribeOptions{
			Durable:       cfg.Durable,
			Ephemeral:     cfg.Ephemeral,
			AckWait:       cfg.AckWait,
			MaxDeliver:    cfg.MaxDeliver,
			MaxAckPending: cfg.MaxAckPending,
		},
	}, proc)
}

func waitForDrain(
	ctx context.Context,
	tracker *drainTracker,
	idle *time.Timer,
	idleDuration time.Duration,
) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tracker.caughtUp:
			return
		case <-tracker.activity:
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			idle.Reset(idleDuration)
		case <-idle.C:
			return
		}
	}
}
