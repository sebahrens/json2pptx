package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	apierrors "github.com/sebahrens/json2pptx/internal/api/errors"
)

func acquireWork(w http.ResponseWriter, sem chan struct{}) bool {
	if sem == nil {
		return true
	}
	select {
	case sem <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusServiceUnavailable, apierrors.CodeRateLimited, "Too many concurrent requests; retry later", nil)
		return false
	}
}

// RequestRefusedError is returned by a semantic renderer or validator for a
// request the server refuses on its limits (too many slides): the handler
// answers 400 with Message rather than a generic 500.
type RequestRefusedError struct {
	Message string
	Details map[string]any
}

func (e *RequestRefusedError) Error() string { return e.Message }

// writeRefusal answers 400 for a RequestRefusedError and reports whether err was one.
func writeRefusal(w http.ResponseWriter, err error) bool {
	var refused *RequestRefusedError
	if !errors.As(err, &refused) {
		return false
	}
	writeError(w, http.StatusBadRequest, apierrors.CodeInvalidRequest, refused.Message, refused.Details)
	return true
}

func writeWorkError(w http.ResponseWriter, ctx context.Context, err error, message string) {
	if writeRefusal(w, err) {
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, apierrors.CodeRequestTimeout, "Request processing timed out", nil)
		return
	}
	slog.Error(message, "error", err)
	writeError(w, http.StatusInternalServerError, apierrors.CodeRenderError, message, nil)
}
