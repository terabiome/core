package eventsub

import (
	"context"
	"encoding/json"
	"fmt"

	eventcontracts "github.com/terabiome/core/pkg/contracts/events"
	"github.com/terabiome/core/pkg/messaging"
)

type processor struct {
	handler Handler
}

func (p processor) Handle(ctx context.Context, message messaging.Message) error {
	var event eventcontracts.DispatchEvent
	if err := json.Unmarshal(message.Data(), &event); err != nil {
		return messaging.Terminal(fmt.Errorf("eventsub: decode event: %w", err))
	}
	if err := event.Validate(); err != nil {
		return messaging.Terminal(err)
	}

	metadata, err := message.Metadata()
	if err != nil {
		metadata = messaging.Metadata{}
	}
	metadata.Subject = message.Subject()

	return p.handler(ctx, event, metadata)
}

type drainProcessor struct {
	processor
	onDelivery func(context.Context, messaging.Message, messaging.Outcome)
}

func (p drainProcessor) ObserveDelivery(
	ctx context.Context,
	message messaging.Message,
	outcome messaging.Outcome,
) {
	p.onDelivery(ctx, message, outcome)
}
