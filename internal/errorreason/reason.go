// Package errorreason provides the canonical reason labels used by server
// responses, logs, traces, and Prometheus metrics.
package errorreason

import (
	"net/http"
	"strings"

	kerrors "github.com/go-kratos/kratos/v3/errors"
)

// ReasonForStatus maps an HTTP status code to its canonical reason label.
func ReasonForStatus(code int) string {
	if code >= http.StatusOK && code < http.StatusMultipleChoices {
		return "OK"
	}
	switch code {
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusRequestEntityTooLarge:
		return "PAYLOAD_TOO_LARGE"
	case 499:
		return "CLIENT_CLOSED"
	case http.StatusServiceUnavailable:
		return "SERVICE_UNAVAILABLE"
	case http.StatusGatewayTimeout:
		return "TIMEOUT"
	}
	if code >= http.StatusInternalServerError {
		return "INTERNAL"
	}
	text := strings.ToUpper(strings.ReplaceAll(http.StatusText(code), " ", "_"))
	if text == "" {
		return "UNKNOWN"
	}
	return text
}

// Reason extracts an explicit Kratos reason or derives one from the error code.
func Reason(err error) string {
	if err == nil {
		return "OK"
	}
	if reason := kerrors.Reason(err); reason != "" {
		return reason
	}
	return ReasonForStatus(kerrors.Code(err))
}
