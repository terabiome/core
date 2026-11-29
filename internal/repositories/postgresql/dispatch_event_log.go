package postgresql

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/terabiome/core/internal/models"
	"github.com/terabiome/core/pkg/database/postgresql/txmanager"
	querybuilder "github.com/terabiome/core/pkg/querybuilder/postgresql/v2"
)

type DispatchEventLogPostgresRepository struct {
	pool *pgxpool.Pool
}

func NewDispatchEventLogPostgresRepository(pool *pgxpool.Pool) *DispatchEventLogPostgresRepository {
	return &DispatchEventLogPostgresRepository{pool: pool}
}

func (r *DispatchEventLogPostgresRepository) BulkInsert(
	ctx context.Context,
	logs []models.DispatchEventLog,
) (int, []uuid.UUID, error) {
	if len(logs) == 0 {
		return 0, nil, nil
	}

	batch := pgx.Batch{}
	for _, log := range logs {
		q, args, err := querybuilder.
			Insert(querybuilder.TableExpr("dispatch_event_logs")).
			Columns(
				"consumer_event_id",
				"dispatch_uuid",
				"event_type",
				"event_version",
				"metadata",
				"data",
				"generated_at",
				"committed_at",
			).
			FromSelect(querybuilder.
				Select(
					querybuilder.UUIDValueExpr(log.ConsumerEventID),
					querybuilder.UUIDValueExpr(log.DispatchUUID),
					querybuilder.TextValueExpr(log.EventType),
					querybuilder.Val{V: log.EventVersion}.Cast("smallint"),
					querybuilder.JSONBValueExpr(log.Metadata),
					querybuilder.JSONBValueExpr(log.Data),
					querybuilder.TimestampTZValueExpr(log.GeneratedAt),
					querybuilder.Raw("NOW()"),
				).
				Where(querybuilder.ExistsExpr(
					querybuilder.
						Select(querybuilder.Raw("1")).
						From("dispatches").
						Where(querybuilder.EqualCheckExpr(
							querybuilder.ColumnExpr("uuid"),
							querybuilder.UUIDValueExpr(log.DispatchUUID),
						)),
				))).
			Build()
		if err != nil {
			return 0, nil, fmt.Errorf("failed to build dispatch event log insert: %w", err)
		}

		batch.Queue(q, args...)
	}

	db, err := txmanager.NewPgxPoolWrapper(ctx, r.pool)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to load transaction from ctx: %w", err)
	}

	results := db.SendBatch(ctx, &batch)
	defer results.Close()

	inserted := 0
	var skipped []uuid.UUID
	for i := range logs {
		tag, execErr := results.Exec()
		if execErr != nil {
			return inserted, skipped, fmt.Errorf("failed to insert dispatch event logs: %w", execErr)
		}
		if tag.RowsAffected() == 0 {
			skipped = append(skipped, logs[i].DispatchUUID)
			continue
		}
		inserted++
	}

	if err := results.Close(); err != nil {
		return inserted, skipped, fmt.Errorf("failed to close dispatch event log batch: %w", err)
	}

	return inserted, skipped, nil
}
