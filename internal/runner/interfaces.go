package runner

import (
	"context"

	"github.com/terabiome/core/runtime/contracts/manifest"
)

type WorkflowService interface {
	PrepareExecutionPlan(ctx context.Context, uow manifest.UnitOfWork) ([]manifest.UnitOfWorkSequenceBatch, error)
}
