package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"room-booking/internal/service"
	"room-booking/internal/telemetry"

	"github.com/rs/zerolog"
)

func TestHTTPMetrics(t *testing.T) {
	router := NewRouter(&applicationStub{}, zerolog.Nop(), telemetry.New())
	for _, target := range []string{"/api/users/1/", "/api/users/42/", "/missing/1", "/missing/2", "/api/missing/3", "/health", "/metrics"} {
		router.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", target, nil))
	}
	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()
	for _, want := range []string{
		`room_booking_http_requests_total{method="GET",route="/api/users/{id}",status="200"} 2`,
		`room_booking_http_requests_total{method="GET",route="unmatched",status="404"} 3`,
		"room_booking_http_requests_in_flight 0\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	if strings.Contains(body, `route="/health"`) || strings.Contains(body, `route="/metrics"`) {
		t.Fatal("service endpoints must be excluded")
	}
}

type panicApplication struct{ applicationStub }

func (*panicApplication) ListUsers(context.Context) ([]service.User, error) {
	panic("test panic")
}

func TestPanicMetrics(t *testing.T) {
	router := NewRouter(&panicApplication{}, zerolog.Nop(), telemetry.New())
	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/api/users/", nil))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", response.Code)
	}
	response = httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	for _, want := range []string{
		`room_booking_http_requests_total{method="GET",route="/api/users",status="500"} 1`,
		"room_booking_http_requests_in_flight 0\n",
	} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}

type blockingApplication struct {
	applicationStub
	started chan struct{}
	release chan struct{}
}

func (a *blockingApplication) ListUsers(context.Context) ([]service.User, error) {
	close(a.started)
	<-a.release
	return nil, nil
}

func TestInFlightDuringRequest(t *testing.T) {
	application := &blockingApplication{started: make(chan struct{}), release: make(chan struct{})}
	router := NewRouter(application, zerolog.Nop(), telemetry.New())
	done := make(chan struct{})
	go func() {
		defer close(done)
		router.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/users/", nil))
	}()
	<-application.started
	response := httptest.NewRecorder()
	router.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	close(application.release)
	<-done
	if !strings.Contains(response.Body.String(), "room_booking_http_requests_in_flight 1\n") {
		t.Fatalf("missing in-flight request: %s", response.Body)
	}
}
