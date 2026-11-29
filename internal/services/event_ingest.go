package services

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	"github.com/terabiome/core/internal/models"
	eventcontracts "github.com/terabiome/core/pkg/contracts/events"
	"github.com/terabiome/core/pkg/logging"
	"github.com/terabiome/core/pkg/messaging"
)

type EventIngest struct {
	baseService
	repository   DispatchEventLogRepository
	batchFetcher EventBatchFetcher
}

func NewEventIngest(
	txManager TransactionManager,
	repository DispatchEventLogRepository,
	batchFetcher EventBatchFetcher,
) *EventIngest {
	return &EventIngest{
		baseService:  newBaseService(txManager),
		repository:   repository,
		batchFetcher: batchFetcher,
	}
}

type eventIngestCounts struct {
	fetched  int
	inserted int
	skipped  int
	terminal int
	failed   int
}

func (c eventIngestCounts) empty() bool {
	return c.fetched == 0 && c.inserted == 0 && c.skipped == 0 && c.terminal == 0 && c.failed == 0
}

func (s *EventIngest) RunIngest(ctx context.Context, batchSize int, fetchWait time.Duration) {
	for ctx.Err() == nil {
		counts, err := s.ingestOnce(ctx, batchSize, fetchWait)
		s.logIngest(ctx, counts)
		if err == nil || ctx.Err() != nil {
			continue
		}

		timer := time.NewTimer(fetchWait)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return
		case <-timer.C:
		}
	}
}

func (s *EventIngest) ingestOnce(
	ctx context.Context,
	batchSize int,
	fetchWait time.Duration,
) (eventIngestCounts, error) {
	var counts eventIngestCounts

	messages, err := s.batchFetcher.Fetch(ctx, batchSize, fetchWait)
	if err != nil {
		if ctx.Err() == nil {
			logging.GetGlobalSlogger().ErrorContext(ctx, "event ingest fetch failed", "error", err)
		}
		for _, message := range messages {
			if nakErr := message.Nak(); nakErr != nil {
				logging.GetGlobalSlogger().ErrorContext(ctx, "failed to negatively acknowledge lifecycle event", "error", nakErr)
			}
		}
		return counts, err
	}

	counts.fetched = len(messages)
	if len(messages) == 0 {
		return counts, nil
	}

	logs := make([]models.DispatchEventLog, 0, len(messages))
	accepted := make([]messaging.Message, 0, len(messages))
	for _, message := range messages {
		log, decodeErr := decodeDispatchEventLog(message.Data())
		if decodeErr != nil {
			counts.terminal++
			logging.GetGlobalSlogger().WarnContext(ctx, "terminating invalid lifecycle event", "error", decodeErr)
			if termErr := message.Term(); termErr != nil {
				logging.GetGlobalSlogger().ErrorContext(ctx, "failed to terminate lifecycle event", "error", termErr)
			}
			continue
		}
		logs = append(logs, log)
		accepted = append(accepted, message)
	}

	if len(accepted) == 0 {
		return counts, nil
	}

	var inserted int
	var skipped []uuid.UUID
	txErr := s.txManager.Wrap(ctx, func(ctx context.Context) error {
		var insertErr error
		inserted, skipped, insertErr = s.repository.BulkInsert(ctx, logs)
		return insertErr
	})
	if txErr != nil {
		counts.failed = len(accepted)
		logging.GetGlobalSlogger().ErrorContext(ctx, "event ingest insert failed", "error", txErr)
		for _, message := range accepted {
			if nakErr := message.Nak(); nakErr != nil {
				logging.GetGlobalSlogger().ErrorContext(ctx, "failed to negatively acknowledge lifecycle event", "error", nakErr)
			}
		}
		return counts, txErr
	}

	counts.inserted = inserted
	counts.skipped = len(skipped)
	for _, dispatchUUID := range skipped {
		logging.GetGlobalSlogger().WarnContext(ctx, "lifecycle event has no dispatch, skipped", "dispatch_uuid", dispatchUUID)
	}

	for _, message := range accepted {
		if ackErr := message.Ack(); ackErr != nil {
			logging.GetGlobalSlogger().ErrorContext(ctx, "failed to acknowledge lifecycle event", "error", ackErr)
		}
	}
	return counts, nil
}

func (s *EventIngest) logIngest(ctx context.Context, counts eventIngestCounts) {
	if counts.empty() {
		return
	}
	logging.GetGlobalSlogger().InfoContext(ctx, "event ingest",
		"fetched", counts.fetched,
		"inserted", counts.inserted,
		"skipped", counts.skipped,
		"terminal", counts.terminal,
		"failed", counts.failed,
	)
}

func decodeDispatchEventLog(data []byte) (models.DispatchEventLog, error) {
	var event eventcontracts.DispatchEvent
	if err := json.Unmarshal(data, &event); err != nil {
		return models.DispatchEventLog{}, fmt.Errorf("failed to decode lifecycle event: %w", err)
	}
	if err := event.Validate(); err != nil {
		return models.DispatchEventLog{}, err
	}

	return models.DispatchEventLog{
		ConsumerEventID: event.EventID,
		DispatchUUID:    event.DispatchUUID,
		EventType:       string(event.Type),
		EventVersion:    event.Version,
		Metadata:        event.Metadata,
		Data:            event.Data,
		GeneratedAt:     event.GeneratedAt.UTC(),
	}, nil
}
