package metrics

import (
	"errors"
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/pplmx/caelum/internal/errorreason"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestReasonTaxonomy(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "nil", err: nil, want: "OK"},
		{name: "explicit kratos reason", err: kerrors.BadRequest("INVALID_ARGUMENT", "bad input"), want: "INVALID_ARGUMENT"},
		{name: "raw not found", err: status.Error(codes.NotFound, "missing"), want: "NOT_FOUND"},
		{name: "raw canceled", err: status.Error(codes.Canceled, "canceled"), want: "CLIENT_CLOSED"},
		{name: "raw deadline", err: status.Error(codes.DeadlineExceeded, "deadline"), want: "TIMEOUT"},
		{name: "raw invalid argument", err: status.Error(codes.InvalidArgument, "invalid"), want: "BAD_REQUEST"},
		{name: "unknown error", err: errors.New("boom"), want: "INTERNAL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errorreason.Reason(tt.err); got != tt.want {
				t.Fatalf("Reason(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}
