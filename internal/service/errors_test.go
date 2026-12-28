package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/pplmx/caelum/internal/biz"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMapError(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		code   int
		reason string
	}{
		{name: "not found", err: fmt.Errorf("post lookup: %w", biz.ErrNotFound), code: 404, reason: "NOT_FOUND"},
		{name: "conflict", err: fmt.Errorf("post insert: %w", biz.ErrConflict), code: 409, reason: "CONFLICT"},
		{
			name:   "invalid argument",
			err:    fmt.Errorf("%w: title is required", biz.ErrInvalidArgument),
			code:   400,
			reason: "INVALID_ARGUMENT",
		},
		{name: "canceled", err: context.Canceled, code: 499, reason: "CLIENT_CLOSED"},
		{name: "deadline", err: context.DeadlineExceeded, code: 504, reason: "TIMEOUT"},
		{name: "internal", err: errors.New("database unavailable"), code: 500, reason: "INTERNAL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mapped := mapError(tt.err)
			if mapped == nil {
				t.Fatal("mapError() returned nil")
			}
			if got := kerrors.Code(mapped); got != tt.code {
				t.Fatalf("code = %d, want %d", got, tt.code)
			}
			if got := kerrors.Reason(mapped); got != tt.reason {
				t.Fatalf("reason = %q, want %q", got, tt.reason)
			}
			if !errors.Is(mapped, tt.err) {
				t.Fatalf("mapped error %v does not preserve cause %v", mapped, tt.err)
			}
			if tt.reason == "CONFLICT" && status.Code(mapped) != codes.AlreadyExists {
				t.Fatalf("conflict gRPC code = %v, want AlreadyExists", status.Code(mapped))
			}
		})
	}

	if mapError(nil) != nil {
		t.Fatal("mapError(nil) must return nil")
	}
}
