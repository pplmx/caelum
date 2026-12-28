package service

import (
	"context"
	"errors"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/pplmx/caelum/internal/biz"
)

func mapError(err error) error {
	if err == nil {
		return nil
	}

	var mapped *kerrors.Error
	switch {
	case errors.Is(err, biz.ErrNotFound):
		mapped = kerrors.NotFound("NOT_FOUND", "resource not found")
	case errors.Is(err, biz.ErrConflict):
		mapped = kerrors.Conflict("CONFLICT", "resource already exists")
	case errors.Is(err, biz.ErrInvalidArgument):
		mapped = kerrors.BadRequest("INVALID_ARGUMENT", err.Error())
	case errors.Is(err, context.Canceled):
		mapped = kerrors.ClientClosed("CLIENT_CLOSED", "client closed request")
	case errors.Is(err, context.DeadlineExceeded):
		mapped = kerrors.GatewayTimeout("TIMEOUT", "request timed out")
	default:
		mapped = kerrors.InternalServer("INTERNAL", "internal server error")
	}
	return mapped.WithCause(err)
}
