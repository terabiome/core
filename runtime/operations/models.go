package operations

import (
	"io"

	"github.com/terabiome/core/runtime/executors/shell"
)

type NodeInfo struct {
	MachineID string `json:"machine_id"`
	Arch      string `json:"arch"`
	OS        string `json:"os"`
}

type OperationEnvironment struct {
	NodeInfo  NodeInfo
	Journaler io.Writer
	Executor  *shell.CommandExecutor
}
