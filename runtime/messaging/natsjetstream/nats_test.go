package natsjetstream

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/terabiome/core/runtime/messaging"
)

type recordingMessage struct {
	ackErr error
	order  *[]string
}

func (m *recordingMessage) Data() []byte                     { return nil }
func (m *recordingMessage) Ack() error                       { return m.record("ack", m.ackErr) }
func (m *recordingMessage) Nak() error                       { return m.record("nak", nil) }
func (m *recordingMessage) NakWithDelay(time.Duration) error { return nil }
func (m *recordingMessage) InProgress() error                { return nil }
func (m *recordingMessage) Term() error                      { return m.record("term", nil) }
func (m *recordingMessage) Headers() map[string][]string     { return nil }
func (m *recordingMessage) Subject() string                  { return "dispatch.events" }
func (m *recordingMessage) Metadata() (messaging.Metadata, error) {
	return messaging.Metadata{}, nil
}

func (m *recordingMessage) record(action string, err error) error {
	if m.order != nil {
		*m.order = append(*m.order, action)
	}
	return err
}

type recordingProcessor struct {
	err      error
	outcomes []messaging.Outcome
	order    *[]string
}

func (p *recordingProcessor) Handle(context.Context, messaging.Message) error {
	return p.err
}

func (p *recordingProcessor) ObserveDelivery(
	_ context.Context,
	_ messaging.Message,
	outcome messaging.Outcome,
) {
	p.outcomes = append(p.outcomes, outcome)
	if p.order != nil {
		*p.order = append(*p.order, "observe")
	}
}

func TestHandleMessageObservesDeliveryOutcome(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		handleErr   error
		ackErr      error
		wantAction  string
		wantOutcome messaging.Outcome
	}{
		"ack": {
			wantAction:  "ack",
			wantOutcome: messaging.OutcomeAck,
		},
		"ack failure": {
			ackErr:      errors.New("ack failed"),
			wantAction:  "ack",
			wantOutcome: messaging.OutcomeAckFailed,
		},
		"term": {
			handleErr:   messaging.Terminal(errors.New("unprocessable")),
			wantAction:  "term",
			wantOutcome: messaging.OutcomeTerm,
		},
		"nak": {
			handleErr:   errors.New("transient"),
			wantAction:  "nak",
			wantOutcome: messaging.OutcomeNak,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var order []string
			message := &recordingMessage{ackErr: tc.ackErr, order: &order}
			processor := &recordingProcessor{err: tc.handleErr, order: &order}

			handleMessage(context.Background(), processor, message, nil)

			if len(processor.outcomes) != 1 {
				t.Fatalf("observed %d deliveries, want 1", len(processor.outcomes))
			}
			if processor.outcomes[0] != tc.wantOutcome {
				t.Fatalf("outcome = %d, want %d", processor.outcomes[0], tc.wantOutcome)
			}
			if len(order) != 2 || order[0] != tc.wantAction || order[1] != "observe" {
				t.Fatalf("order = %v, want [%s observe]", order, tc.wantAction)
			}
		})
	}
}
