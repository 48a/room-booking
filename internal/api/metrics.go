package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"room-booking/internal/telemetry"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func (h *handler) observeRequests(metrics *telemetry.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" || r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			response := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			metrics.RequestStarted()
			defer func() {
				route := chi.RouteContext(r.Context()).RoutePattern()
				if route == "" || strings.HasSuffix(route, "/*") || response.Status() == http.StatusMethodNotAllowed {
					route = "unmatched"
				}
				status := response.Status()
				if status == 0 {
					status = http.StatusOK
				}
				metrics.RequestFinished(r.Method, route, status, time.Since(start))
			}()
			next.ServeHTTP(response, r)
		})
	}
}

func (h *handler) recoverRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				h.log.Error().Interface("panic", recovered).Msg("request panicked")
				writeError(w, http.StatusInternalServerError, errors.New("internal server error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}
