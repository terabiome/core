package runner

import (
	"context"
	"runtime"
	"time"

	"github.com/terabiome/core/runtime/contracts/manifest"
	"github.com/terabiome/core/runtime/executors/shell"
	"github.com/terabiome/core/runtime/journalers"
	"github.com/terabiome/core/runtime/logging"
	"github.com/terabiome/core/runtime/operations"
	"github.com/terabiome/core/runtime/workflow"
)

type ShellRunner struct {
	logger         logging.Logger
	registry       *operations.Registry
	maxConcurrency int
}

func NewShellRunner(
	logger logging.Logger,
	registry *operations.Registry,
) *ShellRunner {
	return &ShellRunner{
		logger:         logger,
		registry:       registry,
		maxConcurrency: runtime.NumCPU(),
	}
}

func (r *ShellRunner) Run(ctx context.Context, uow manifest.UnitOfWork) error {
	journaler, _ := journalers.NewJournaler(journalers.JournalerParameters{
		MaxRecords:    50,
		FlushInterval: 1 * time.Second,
		BatchFn: func(entries []journalers.JournalEntry) {
			for _, e := range entries {
				r.logger.InfoContext(ctx, e.Message,
					"timestamp", e.Timestamp.Format(time.RFC3339),
					"source", e.Source,
				)
			}
		},
	})
	journaler.Start()
	defer journaler.Close()

	env := &operations.OperationEnvironment{
		NodeInfo:  r.probeNode(),
		Journaler: journaler,
		Executor:  shell.NewCommandExecutor(r.logger),
	}

	wfExec := workflow.NewWorkflowExecutor(env, r.registry, r.maxConcurrency, nil)
	r.logger.InfoContext(ctx, "Starting local execution...")
	return wfExec.ExecuteAsDAG(ctx, uow.Sequences)
}

func (r *ShellRunner) probeNode() operations.NodeInfo {
	return operations.NodeInfo{
		MachineID: "local-shell",
		Arch:      runtime.GOARCH,
		OS:        runtime.GOOS,
	}
}
