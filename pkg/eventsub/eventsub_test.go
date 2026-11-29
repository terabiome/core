package eventsub

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"uuid"

	eventcontracts "github.com/terabiome/core/pkg/contracts/events"
	"github.com/terabiome/core/pkg/messaging"
	"github.com/terabiome/core/pkg/messaging/natsjetstream"
)

type fakeMessage struct {
	data     []byte
	subject  string
	metadata messaging.Metadata
	metaErr  error
	ackErr   error
}

func (m fakeMessage) Data() []byte                          { return m.data }
func (m fakeMessage) Ack() error                            { return m.ackErr }
func (m fakeMessage) Nak() error                            { return nil }
func (m fakeMessage) NakWithDelay(time.Duration) error      { return nil }
func (m fakeMessage) InProgress() error                     { return nil }
func (m fakeMessage) Term() error                           { return nil }
func (m fakeMessage) Headers() map[string][]string          { return nil }
func (m fakeMessage) Subject() string                       { return m.subject }
func (m fakeMessage) Metadata() (messaging.Metadata, error) { return m.metadata, m.metaErr }

func validPayload(t *testing.T) []byte {
	t.Helper()

	payload, err := json.Marshal(eventcontracts.DispatchEvent{
		Version:      eventcontracts.CurrentVersion,
		EventID:      uuid.NewV7(),
		DispatchUUID: uuid.NewV7(),
		UOWUUID:      uuid.NewV7(),
		Type:         eventcontracts.TypeDispatchStart,
		Metadata:     json.RawMessage(`{}`),
		Data:         json.RawMessage(`{}`),
		GeneratedAt:  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("json.Marshal(event) = %v", err)
	}
	return payload
}

func TestProcessorHandlesValidEvent(t *testing.T) {
	t.Parallel()

	called := false
	processor := processor{handler: func(
		ctx context.Context,
		event eventcontracts.DispatchEvent,
		metadata messaging.Metadata,
	) error {
		called = true
		if event.Version != eventcontracts.CurrentVersion {
			t.Fatalf("version = %d", event.Version)
		}
		if metadata.Subject != "dispatch.events" {
			t.Fatalf("subject = %q", metadata.Subject)
		}
		return nil
	}}

	message := fakeMessage{
		data:     validPayload(t),
		subject:  "dispatch.events",
		metadata: messaging.Metadata{Stream: "DISPATCH_EVENTS", NumDelivered: 2},
	}
	if err := processor.Handle(context.Background(), message); err != nil {
		t.Fatalf("Handle() = %v", err)
	}
	if !called {
		t.Fatal("handler was not called")
	}
}

func TestProcessorTerminatesMalformedEvent(t *testing.T) {
	t.Parallel()

	processor := processor{handler: func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		t.Fatal("handler must not be called")
		return nil
	}}

	for name, message := range map[string]fakeMessage{
		"invalid json": {data: []byte("not json")},
		"invalid event": {
			data: []byte(`{"event_id":"018f0000-0000-7000-8000-000000000010"}`),
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := processor.Handle(context.Background(), message)
			if !messaging.IsTerminal(err) {
				t.Fatalf("Handle() = %v, want terminal", err)
			}
		})
	}
}

type fakeConsumer struct {
	source    messaging.Source
	options   natsjetstream.SubscribeOptions
	messages  []fakeMessage
	late      []fakeMessage
	processor messaging.Processor[messaging.Message]
	ctx       context.Context
	err       error
	once      sync.Once
	lateOnce  sync.Once
}

func (c *fakeConsumer) Consume(
	ctx context.Context,
	source messaging.Source,
	processor messaging.Processor[messaging.Message],
) (*messaging.Subscription, error) {
	c.source = source
	c.processor = processor
	c.ctx = ctx
	if options, ok := source.Options.(natsjetstream.SubscribeOptions); ok {
		c.options = options
	}
	if c.err != nil {
		return nil, c.err
	}
	for _, message := range c.messages {
		deliverMessage(ctx, processor, message)
	}

	done := make(chan struct{})
	closeDone := func() { c.once.Do(func() { close(done) }) }
	drain := func() {
		c.lateOnce.Do(func() {
			for _, message := range c.late {
				deliverMessage(c.ctx, c.processor, message)
			}
			closeDone()
		})
	}
	return messaging.NewSubscription(source, closeDone, drain, done), nil
}

func deliverMessage(
	ctx context.Context,
	processor messaging.Processor[messaging.Message],
	message messaging.Message,
) {
	handleErr := processor.Handle(ctx, message)
	outcome := messaging.OutcomeAck
	switch {
	case handleErr == nil:
		if err := message.Ack(); err != nil {
			outcome = messaging.OutcomeAckFailed
		}
	case messaging.IsTerminal(handleErr):
		outcome = messaging.OutcomeTerm
		_ = message.Term()
	default:
		outcome = messaging.OutcomeNak
		_ = message.Nak()
	}

	if observer, ok := processor.(messaging.DeliveryObserver); ok {
		observer.ObserveDelivery(ctx, message, outcome)
	}
}

func drainConfig() Config {
	return Config{
		Stream:    "DISPATCH_EVENTS",
		Subject:   "dispatch.events",
		Ephemeral: true,
		DrainIdle: time.Second,
	}
}

func TestDrainStopsWhenCaughtUp(t *testing.T) {
	t.Parallel()

	var handled atomic.Int64
	consumer := &fakeConsumer{messages: []fakeMessage{
		{data: validPayload(t), metadata: messaging.Metadata{NumPending: 1}},
		{data: validPayload(t), metadata: messaging.Metadata{NumPending: 0}},
	}}

	result, err := Drain(context.Background(), consumer, drainConfig(), func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		handled.Add(1)
		return nil
	})

	if err != nil {
		t.Fatalf("Drain() = %v", err)
	}
	if result.Drained != 2 || handled.Load() != 2 {
		t.Fatalf("drained = %d, handled = %d, want 2", result.Drained, handled.Load())
	}
}

func TestDrainFallsBackToIdle(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.DrainIdle = 20 * time.Millisecond
	start := time.Now()

	result, err := Drain(context.Background(), &fakeConsumer{}, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		t.Fatal("handler must not be called")
		return nil
	})

	if err != nil {
		t.Fatalf("Drain() = %v", err)
	}
	if result.Drained != 0 {
		t.Fatalf("drained = %d, want 0", result.Drained)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("idle fallback took %s", elapsed)
	}
}

func TestDrainCountsTerminated(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.DrainIdle = 20 * time.Millisecond
	consumer := &fakeConsumer{messages: []fakeMessage{
		{data: []byte("not json"), metadata: messaging.Metadata{NumPending: 0}},
	}}

	result, err := Drain(context.Background(), consumer, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		t.Fatal("handler must not be called")
		return nil
	})

	if err != nil {
		t.Fatalf("Drain() = %v", err)
	}
	if result.Drained != 0 {
		t.Fatalf("drained = %d, want 0", result.Drained)
	}
	if result.Terminated != 1 {
		t.Fatalf("terminated = %d, want 1", result.Terminated)
	}
}

func TestDrainExcludesFailedAck(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.DrainIdle = 20 * time.Millisecond
	consumer := &fakeConsumer{messages: []fakeMessage{
		{
			data:     validPayload(t),
			metadata: messaging.Metadata{NumPending: 0},
			ackErr:   errors.New("ack failed"),
		},
	}}

	result, err := Drain(context.Background(), consumer, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return nil
	})

	if err != nil {
		t.Fatalf("Drain() = %v", err)
	}
	if result.Drained != 0 {
		t.Fatalf("drained = %d, want 0", result.Drained)
	}
	if result.Failed != 1 {
		t.Fatalf("failed = %d, want 1", result.Failed)
	}
}

func TestDrainDoesNotCatchUpOnMetadataError(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.DrainIdle = 20 * time.Millisecond
	consumer := &fakeConsumer{messages: []fakeMessage{
		{
			data:    validPayload(t),
			metaErr: errors.New("metadata unavailable"),
		},
	}}

	result, err := Drain(context.Background(), consumer, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return nil
	})

	if err != nil {
		t.Fatalf("Drain() = %v", err)
	}
	if result.Drained != 1 {
		t.Fatalf("drained = %d, want 1", result.Drained)
	}
}

func TestDrainIgnoresHandlerFailure(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.DrainIdle = 20 * time.Millisecond
	consumer := &fakeConsumer{messages: []fakeMessage{
		{data: validPayload(t), metadata: messaging.Metadata{NumPending: 0}},
	}}

	result, err := Drain(context.Background(), consumer, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return errors.New("handler failed")
	})

	if err != nil {
		t.Fatalf("Drain() = %v", err)
	}
	if result.Drained != 0 || result.Terminated != 0 || result.Failed != 0 {
		t.Fatalf("result = %+v, want zero counts", result)
	}
}

func TestDrainCountsMessageSettledDuringDrain(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.DrainIdle = 20 * time.Millisecond
	consumer := &fakeConsumer{late: []fakeMessage{
		{data: validPayload(t), metadata: messaging.Metadata{NumPending: 0}},
	}}

	result, err := Drain(context.Background(), consumer, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return nil
	})

	if err != nil {
		t.Fatalf("Drain() = %v", err)
	}
	if result.Drained != 1 {
		t.Fatalf("drained = %d, want 1", result.Drained)
	}
}

func TestDrainResultErr(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		result  DrainResult
		wantErr bool
	}{
		"clean":          {result: DrainResult{Drained: 3, Terminated: 1}},
		"ack failed":     {result: DrainResult{Drained: 3, Failed: 1}, wantErr: true},
		"nothing at all": {result: DrainResult{}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := tc.result.Err()
			if tc.wantErr && err == nil {
				t.Fatal("Err() = nil, want error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("Err() = %v, want nil", err)
			}
		})
	}
}

func TestDrainTrackerOutcomes(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		outcome      messaging.Outcome
		metadata     messaging.Metadata
		metaErr      error
		drained      int64
		terminated   int64
		failed       int64
		wantActivity bool
		wantCaughtUp bool
	}{
		"ack caught up": {
			outcome:      messaging.OutcomeAck,
			metadata:     messaging.Metadata{NumPending: 0},
			drained:      1,
			wantActivity: true,
			wantCaughtUp: true,
		},
		"ack with pending": {
			outcome:      messaging.OutcomeAck,
			metadata:     messaging.Metadata{NumPending: 3},
			drained:      1,
			wantActivity: true,
		},
		"term caught up": {
			outcome:      messaging.OutcomeTerm,
			metadata:     messaging.Metadata{NumPending: 0},
			terminated:   1,
			wantActivity: true,
			wantCaughtUp: true,
		},
		"nak": {
			outcome: messaging.OutcomeNak,
		},
		"ack failed": {
			outcome:  messaging.OutcomeAckFailed,
			metadata: messaging.Metadata{NumPending: 0},
			failed:   1,
		},
		"metadata error": {
			outcome:      messaging.OutcomeAck,
			metaErr:      errors.New("metadata unavailable"),
			drained:      1,
			wantActivity: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tracker := newDrainTracker()
			tracker.observe(fakeMessage{metadata: tc.metadata, metaErr: tc.metaErr}, tc.outcome)

			result := tracker.result()
			if result.Drained != tc.drained || result.Terminated != tc.terminated || result.Failed != tc.failed {
				t.Fatalf("result = %+v, want drained=%d terminated=%d failed=%d",
					result, tc.drained, tc.terminated, tc.failed)
			}
			if got := channelSignalled(tracker.activity); got != tc.wantActivity {
				t.Fatalf("activity signalled = %t, want %t", got, tc.wantActivity)
			}
			if got := channelSignalled(tracker.caughtUp); got != tc.wantCaughtUp {
				t.Fatalf("caught up signalled = %t, want %t", got, tc.wantCaughtUp)
			}
		})
	}
}

func channelSignalled(channel <-chan struct{}) bool {
	select {
	case <-channel:
		return true
	default:
		return false
	}
}

func TestSubscribePropagatesEphemeral(t *testing.T) {
	t.Parallel()

	consumer := &fakeConsumer{}
	if _, err := Subscribe(context.Background(), consumer, drainConfig(), func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return nil
	}); err != nil {
		t.Fatalf("Subscribe() = %v", err)
	}
	if !consumer.options.Ephemeral {
		t.Fatal("ephemeral consumer option was not set")
	}
	if consumer.options.Durable != "" {
		t.Fatalf("durable = %q, want empty", consumer.options.Durable)
	}
}

func TestSubscribePropagatesDurable(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.Ephemeral = false
	cfg.Durable = "my-service"
	consumer := &fakeConsumer{}
	if _, err := Subscribe(context.Background(), consumer, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return nil
	}); err != nil {
		t.Fatalf("Subscribe() = %v", err)
	}
	if consumer.options.Ephemeral {
		t.Fatal("durable subscription was marked ephemeral")
	}
	if consumer.options.Durable != "my-service" {
		t.Fatalf("durable = %q", consumer.options.Durable)
	}
}

func TestSubscribeRejectsEphemeralWithDurable(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.Durable = "my-service"
	if _, err := Subscribe(context.Background(), &fakeConsumer{}, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return nil
	}); err == nil {
		t.Fatal("Subscribe() = nil, want error")
	}
}

func TestSubscribeRejectsEmptyDurable(t *testing.T) {
	t.Parallel()

	cfg := drainConfig()
	cfg.Ephemeral = false
	if _, err := Subscribe(context.Background(), &fakeConsumer{}, cfg, func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		return nil
	}); err == nil {
		t.Fatal("Subscribe() = nil, want error")
	}
}

func TestDrainRejectsNilHandler(t *testing.T) {
	t.Parallel()

	if _, err := Drain(context.Background(), &fakeConsumer{}, drainConfig(), nil); err == nil {
		t.Fatal("Drain() = nil, want error")
	}
}

func TestProcessorIgnoresMetadataError(t *testing.T) {
	t.Parallel()

	processed := false
	processor := processor{handler: func(
		context.Context,
		eventcontracts.DispatchEvent,
		messaging.Metadata,
	) error {
		processed = true
		return nil
	}}

	message := fakeMessage{
		data:    validPayload(t),
		subject: "dispatch.events",
		metaErr: errors.New("not a jetstream message"),
	}
	if err := processor.Handle(context.Background(), message); err != nil {
		t.Fatalf("Handle() = %v", err)
	}
	if !processed {
		t.Fatal("handler was not called")
	}
}
