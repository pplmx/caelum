package service

import (
	"context"
	"errors"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/pplmx/caelum/internal/biz"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// conflictError keeps HTTP 409 semantics while exposing the semantically
// equivalent gRPC AlreadyExists status code.
type conflictError struct {
	err *kerrors.Error
}

func newConflictError(cause error) error {
	return &conflictError{
		err: kerrors.Conflict("CONFLICT", "resource already exists").WithCause(cause),
	}
}

func (e *conflictError) Error() string {
	return e.err.Error()
}

func (e *conflictError) Unwrap() error {
	return e.err
}

func (e *conflictError) GRPCStatus() *status.Status {
	st, _ := status.New(codes.AlreadyExists, e.err.Message).
		WithDetails(&errdetails.ErrorInfo{
			Reason:   e.err.Reason,
			Metadata: e.err.Metadata,
		})
	return st
}

func mapError(err error) error {
	if err == nil {
		return nil
	}

	var mapped *kerrors.Error
	switch {
	case errors.Is(err, biz.ErrNotFound):
		mapped = kerrors.NotFound("NOT_FOUND", "resource not found")
	case errors.Is(err, biz.ErrConflict):
		return newConflictError(err)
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
