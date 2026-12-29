package metrics

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestErrorReasonFallsBackForRawGRPCStatus(t *testing.T) {
	err := status.Error(codes.NotFound, "unknown service")
	if got := errorReason(err); got != "NOT_FOUND" {
		t.Fatalf("errorReason(raw NotFound) = %q, want NOT_FOUND", got)
	}
}
