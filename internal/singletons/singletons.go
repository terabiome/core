package singletons

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/terabiome/core/internal/config"
	"github.com/terabiome/core/internal/database"
	"github.com/terabiome/core/internal/repositories/postgresql"
	"github.com/terabiome/core/internal/services"
	"github.com/terabiome/core/pkg/database/postgresql/txmanager"
	"github.com/terabiome/core/runtime/logging"
	"github.com/terabiome/core/runtime/messaging/natsjetstream"
)

type Singletons struct {
	TxManager *txmanager.TxManager
	messagingSingletons
	repositorySingletons
	serviceSingletons
}

type repositorySingletons struct {
	UnitOfWorkRepository       *postgresql.UnitOfWorkPostgresRepository
	DispatchRepository         *postgresql.DispatchPostgresRepository
	DispatchEventLogRepository *postgresql.DispatchEventLogPostgresRepository
}

type serviceSingletons struct {
	UnitOfWorkService  *services.UnitOfWork
	DispatchService    *services.Dispatch
	EventIngestService *services.EventIngest
}

type messagingSingletons struct {
	NATSJetstream *natsjetstream.Client
}

var sings *Singletons

func InitLogger() {
	cfg := config.Get().Logger
	logging.InitGlobalSlogger(logging.Config{
		Level:  cfg.Level,
		Format: cfg.Format,
	})
}

func Init() error {
	log.Println("Constructing singletons")
	InitLogger()

	if err := database.Init(); err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}

	// hardcode postgresql for now
	pool := database.GetPool()
	txManager := txmanager.NewTxManager(pool)
	repositoryWrapper := repositorySingletons{
		UnitOfWorkRepository:       postgresql.NewUnitOfWorkPostgresRepository(pool),
		DispatchRepository:         postgresql.NewDispatchPostgresRepository(pool),
		DispatchEventLogRepository: postgresql.NewDispatchEventLogPostgresRepository(pool),
	}

	sings = &Singletons{
		TxManager:            txManager,
		repositorySingletons: repositoryWrapper,
		UnitOfWorkService: services.NewUnitOfWork(
			txManager,
			repositoryWrapper.UnitOfWorkRepository,
		),
	}

	logging.GetGlobalSlogger().Info("Constructed singletons")
	return nil
}

// InitDispatch wires NATS and the dispatch batch service. Call after Init.
func InitDispatch(ctx context.Context) error {
	if sings == nil || sings.TxManager == nil || sings.UnitOfWorkRepository == nil || sings.DispatchRepository == nil {
		return errors.New("singletons.Init must run before InitDispatch")
	}

	js := natsjetstream.New(
		natsjetstream.Config{
			URL: config.Get().NATS.URL,
		},
		logging.NewSlogger(
			logging.Config{
				Level:  config.Get().Logger.Level,
				Format: config.Get().Logger.Format,
			},
			map[string]any{
				"scope": "jetstream",
			},
		),
	)
	if err := js.Connect(); err != nil {
		return fmt.Errorf("failed to setup NATS Jetstream wrapper: %w", err)
	}
	if err := EnsureEventStream(ctx, js); err != nil {
		return err
	}

	sings.messagingSingletons = messagingSingletons{NATSJetstream: js}
	sings.DispatchService = services.NewDispatch(
		sings.TxManager,
		sings.UnitOfWorkRepository,
		sings.DispatchRepository,
		js,
	)
	return nil
}

func EnsureEventStream(ctx context.Context, client *natsjetstream.Client) error {
	cfg := config.Get().EventStream
	if err := client.EnsureStream(ctx, natsjetstream.StreamOptions{
		Name:     cfg.Name,
		Subjects: []string{cfg.Subject},
		MaxAge:   cfg.Retention,
		Storage:  cfg.Storage,
		Replicas: cfg.Replicas,
	}); err != nil {
		return fmt.Errorf("failed to ensure event stream: %w", err)
	}
	logging.GetGlobalSlogger().Info(
		"event stream ready",
		"stream", cfg.Name,
		"subject", cfg.Subject,
		"retention", cfg.Retention,
	)
	return nil
}

func CloseDispatch() error {
	if sings == nil || sings.NATSJetstream == nil {
		return nil
	}
	if err := sings.NATSJetstream.Close(); err != nil {
		return fmt.Errorf("failed to close NATS connection: %w", err)
	}
	return nil
}

func InitEventIngest(ctx context.Context) error {
	if sings == nil || sings.TxManager == nil || sings.DispatchEventLogRepository == nil {
		return errors.New("singletons.Init must run before InitEventIngest")
	}
	if sings.NATSJetstream == nil {
		return errors.New("singletons.InitDispatch must run before InitEventIngest")
	}

	cfg := config.Get().EventIngest
	streamCfg := config.Get().EventStream

	fetcher, err := sings.NATSJetstream.NewFetcher(ctx, natsjetstream.FetchOptions{
		Stream:        streamCfg.Name,
		Subject:       streamCfg.Subject,
		Durable:       cfg.Durable,
		AckWait:       cfg.AckWait,
		MaxDeliver:    cfg.MaxDeliver,
		MaxAckPending: cfg.MaxAckPending,
		Override:      true,
	})
	if err != nil {
		return fmt.Errorf("failed to initialize event ingest fetcher: %w", err)
	}

	sings.EventIngestService = services.NewEventIngest(
		sings.TxManager,
		sings.DispatchEventLogRepository,
		fetcher,
	)
	return nil
}

func Get() *Singletons {
	return sings
}
