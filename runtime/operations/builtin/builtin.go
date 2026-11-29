package builtin

import (
	"fmt"

	"github.com/terabiome/core/runtime/operations"
	"github.com/terabiome/core/runtime/operations/k3s"
	"github.com/terabiome/core/runtime/operations/kernel"
	"github.com/terabiome/core/runtime/operations/shell"
	"github.com/terabiome/core/runtime/operations/systemd"
)

type registration struct {
	name    string
	factory operations.Factory
}

var registrations = []registration{
	{shell.Name, shell.NewCmdOperation},
	{kernel.NameModifyModulesConfig, kernel.NewModifyModulesConfigOperation},
	{kernel.NameModifyParametersConfig, kernel.NewModifyParametersConfigOperation},
	{systemd.NameConfigureUnit, systemd.NewConfigureUnitOperation},
	{k3s.NameModifyConfig, k3s.NewModifyConfigOperation},
	{k3s.NameInstallBinary, k3s.NewInstallBinaryOperation},
}

func Register(registry *operations.Registry) error {
	for _, reg := range registrations {
		if err := registry.Register(reg.name, reg.factory); err != nil {
			return fmt.Errorf("failed to register built-in operation %q: %w", reg.name, err)
		}
	}
	return nil
}

func NewRegistry() (*operations.Registry, error) {
	registry := operations.NewRegistry()
	if err := Register(registry); err != nil {
		return nil, err
	}
	return registry, nil
}
