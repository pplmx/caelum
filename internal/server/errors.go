package server

import (
	"errors"
	"net/http"
	"strings"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"google.golang.org/grpc/status"
)

const maxRequestBodyErrMsg = "request body too large"

type errorInfo struct {
	code    int
	reason  string
	message string
}

// safeErrorInfo extracts only the client-facing error fields. Causes and
// arbitrary non-Kratos error strings are intentionally discarded so request
// payloads and database details cannot leak into logs, traces, or HTTP errors.
func safeErrorInfo(err error) errorInfo {
	if err == nil {
		return errorInfo{}
	}

	var ke *kerrors.Error
	if errors.As(err, &ke) {
		return normalizeErrorInfo(int(ke.Code), ke.Reason, ke.Message)
	}
	if _, ok := status.FromError(err); ok {
		ke = kerrors.FromError(err)
		return normalizeErrorInfo(int(ke.Code), ke.Reason, ke.Message)
	}
	return errorInfo{
		code:    http.StatusInternalServerError,
		reason:  "INTERNAL",
		message: "internal server error",
	}
}

func normalizeErrorInfo(code int, reason, message string) errorInfo {
	if code < http.StatusBadRequest || code > 599 {
		code = http.StatusInternalServerError
	}
	if message == "" {
		message = http.StatusText(code)
	}
	if reason == "" {
		if code >= http.StatusInternalServerError {
			reason = "INTERNAL"
		} else {
			reason = strings.ToUpper(strings.ReplaceAll(http.StatusText(code), " ", "_"))
		}
	}
	return errorInfo{code: code, reason: reason, message: message}
}

// sanitizeError returns a Kratos error without a wrapped cause. It is used
// where errors cross observability or response boundaries, keeping the public
// code, reason, and message unchanged.
func sanitizeError(err error) error {
	if err == nil {
		return nil
	}
	info := safeErrorInfo(err)
	return kerrors.New(info.code, info.reason, info.message)
}

func payloadTooLargeError() error {
	return kerrors.New(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", maxRequestBodyErrMsg)
}
