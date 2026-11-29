package services

import (
	"context"
	"time"
	"uuid"

	"github.com/terabiome/core/internal/models"
	"github.com/terabiome/core/internal/repositories"
	"github.com/terabiome/core/runtime/messaging"
)

// Not wrapper around units_of_works table, but for all around "Unit of Works"
type UnitOfWorkRepository interface {
	Create(ctx context.Context, uow models.UnitOfWork) error
	FilterByUnstaged(ctx context.Context, limit int) ([]models.UnitOfWork, error)
	UpdateByUUID(ctx context.Context, uow models.UnitOfWork) error
}

type DispatchRepository interface {
	BulkInsert(ctx context.Context, dispatches []models.Dispatch) error
	FilterByStatus(ctx context.Context, status models.DispatchStatus, limit int) (*repositories.DispatchFilterOutput, error)
	Update(ctx context.Context, input repositories.DispatchUpdateInput) error
	BulkUpdate(ctx context.Context, input []repositories.DispatchUpdateInput) error
}

type DispatchEventLogRepository interface {
	BulkInsert(ctx context.Context, logs []models.DispatchEventLog) (int, []uuid.UUID, error)
}

type EventBatchFetcher interface {
	Fetch(ctx context.Context, batch int, wait time.Duration) ([]messaging.Message, error)
}

// orchestrate Repository call here, or whatever you like
type TransactionManager interface {
	Wrap(ctx context.Context, fn func(ctx context.Context) error) error
}

type ServiceLeaseRepository interface {
	ClaimOrUpdate(ctx context.Context, agentID string, secretHash string, metadata map[string]any) error
	UpdateHeartbeat(ctx context.Context, agentID string) error
	GetActiveAgentsByCapability(ctx context.Context, capability string) ([]string, error)
	ExpireLease(ctx context.Context, agentID string) error
	GetStatus(ctx context.Context, agentID string) (string, error)
}
