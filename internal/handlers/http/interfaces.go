package httphandlers

import (
	"context"

	"github.com/go-playground/validator/v10"
	"github.com/terabiome/core/runtime/contracts/manifest"
)

type UnitOfWorkService interface {
	Submit(ctx context.Context, request manifest.UnitOfWork) error
}

type Validatable interface {
	Validate(validator *validator.Validate) error
}
