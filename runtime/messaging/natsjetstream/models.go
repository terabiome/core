package natsjetstream

import (
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/terabiome/core/runtime/messaging"
)

type Message struct {
	Raw jetstream.Msg
}

// Ack implements [messaging.Message].
func (m Message) Ack() error {
	return m.Raw.Ack()
}

// Data implements [messaging.Message].
func (m Message) Data() []byte {
	return m.Raw.Data()
}

// Headers implements [messaging.Message].
func (m Message) Headers() map[string][]string {
	return m.Raw.Headers()
}

func (m Message) Subject() string {
	return m.Raw.Subject()
}

func (m Message) Metadata() (messaging.Metadata, error) {
	meta, err := m.Raw.Metadata()
	if err != nil {
		return messaging.Metadata{}, err
	}
	return messaging.Metadata{
		Subject:          m.Raw.Subject(),
		Stream:           meta.Stream,
		Consumer:         meta.Consumer,
		StreamSequence:   meta.Sequence.Stream,
		ConsumerSequence: meta.Sequence.Consumer,
		NumDelivered:     meta.NumDelivered,
		NumPending:       meta.NumPending,
		Timestamp:        meta.Timestamp,
	}, nil
}

// Nak implements [messaging.Message].
func (m Message) Nak() error {
	return m.Raw.Nak()
}

// NakWithDelay implements [messaging.Message].
func (m Message) NakWithDelay(delay time.Duration) error {
	return m.Raw.NakWithDelay(delay)
}

// InProgress implements [messaging.Message].
func (m Message) InProgress() error {
	return m.Raw.InProgress()
}

// Term implements [messaging.Message].
func (m Message) Term() error {
	return m.Raw.Term()
}
