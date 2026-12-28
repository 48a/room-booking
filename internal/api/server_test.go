package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"room-booking/internal/service"
	"room-booking/internal/telemetry"

	"github.com/rs/zerolog"
)

type contextKey struct{}

type applicationStub struct {
	createUserContext context.Context
}

func (s *applicationStub) CreateUser(ctx context.Context, user service.User) (service.User, error) {
	s.createUserContext = ctx
	user.ID = 1
	return user, nil
}

func (s *applicationStub) GetUser(context.Context, int64) (service.User, error) {
	return service.User{}, nil
}

func (s *applicationStub) ListUsers(context.Context) ([]service.User, error) {
	return nil, nil
}

func (s *applicationStub) UpdateUser(context.Context, int64, service.User) (service.User, error) {
	return service.User{}, nil
}

func (s *applicationStub) DeleteUser(context.Context, int64) error {
	return nil
}

func (s *applicationStub) CreateRoom(context.Context, service.Room) (service.Room, error) {
	return service.Room{}, nil
}

func (s *applicationStub) GetRoom(context.Context, int64) (service.Room, error) {
	return service.Room{}, nil
}

func (s *applicationStub) ListRooms(context.Context) ([]service.Room, error) {
	return nil, nil
}

func (s *applicationStub) UpdateRoom(context.Context, int64, service.Room) (service.Room, error) {
	return service.Room{}, nil
}

func (s *applicationStub) DeleteRoom(context.Context, int64) error {
	return nil
}

func (s *applicationStub) CreateBooking(context.Context, service.CreateBookingInput) (service.Booking, error) {
	return service.Booking{}, nil
}

func (s *applicationStub) GetBooking(context.Context, int64) (service.Booking, error) {
	return service.Booking{}, nil
}

func (s *applicationStub) ListBookings(context.Context) ([]service.Booking, error) {
	return nil, nil
}

func (s *applicationStub) UpdateBooking(context.Context, int64, service.Booking) (service.Booking, error) {
	return service.Booking{}, nil
}

func (s *applicationStub) DeleteBooking(context.Context, int64) error {
	return nil
}

func TestAppVersionHeader(t *testing.T) {
	for _, tc := range []struct{ version, want string }{
		{"v2", "v2"},
		{"", "dev"},
	} {
		t.Setenv("APP_VERSION", tc.version)
		router := NewRouter(&applicationStub{}, zerolog.Nop(), telemetry.New())
		for _, path := range []string{"/", "/health", "/metrics", "/api/users/", "/missing"} {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("X-App-Version", "client-value")
			response := httptest.NewRecorder()
			router.Handler().ServeHTTP(response, request)
			if got := response.Result().Header.Get("X-App-Version"); got != tc.want {
				t.Errorf("GET %s: X-App-Version = %q, want %q", path, got, tc.want)
			}
		}
	}
}

func TestCreateUserPassesRequestContextToApplication(t *testing.T) {
	t.Parallel()

	application := &applicationStub{}
	router := NewRouter(application, zerolog.Nop(), telemetry.New())
	request := httptest.NewRequest(http.MethodPost, "/api/users/", strings.NewReader(`{"name":"Anna"}`))
	request = request.WithContext(context.WithValue(request.Context(), contextKey{}, "request value"))
	response := httptest.NewRecorder()

	router.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusCreated)
	}
	if got := application.createUserContext.Value(contextKey{}); got != "request value" {
		t.Fatalf("application context value = %v, want request value", got)
	}

	var body userResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body != (userResponse{ID: 1, Name: "Anna"}) {
		t.Fatalf("response = %#v, want user id 1 and name Anna", body)
	}
}

func TestCreateUserRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	router := NewRouter(&applicationStub{}, zerolog.Nop(), telemetry.New())
	request := httptest.NewRequest(http.MethodPost, "/api/users/", strings.NewReader(`{"name":"Anna","role":"admin"}`))
	response := httptest.NewRecorder()

	router.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

// failingApplication lets a test decide what a single call returns.
type failingApplication struct {
	applicationStub
	bookingsErr   error
	usersErr      error
	createUserErr error
}

func (a *failingApplication) CreateUser(context.Context, service.User) (service.User, error) {
	return service.User{}, a.createUserErr
}

func (a *failingApplication) CreateBooking(context.Context, service.CreateBookingInput) (service.Booking, error) {
	return service.Booking{}, a.bookingsErr
}

func (a *failingApplication) GetBooking(context.Context, int64) (service.Booking, error) {
	return service.Booking{}, a.bookingsErr
}

func (a *failingApplication) GetUser(context.Context, int64) (service.User, error) {
	return service.User{}, a.usersErr
}

func serveError(t *testing.T, application *failingApplication, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	var logs bytes.Buffer
	router := NewRouter(application, zerolog.New(&logs), telemetry.New())
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()

	router.Handler().ServeHTTP(response, request)
	if logs.Len() > 0 {
		t.Logf("server log: %s", logs.String())
	}
	return response
}

func decodeError(t *testing.T, response *httptest.ResponseRecorder) errorResponse {
	t.Helper()

	var body errorResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return body
}

const bookingBody = `{"user_id":1,"start_time":"2026-10-02T12:00:00Z","end_time":"2026-10-02T13:00:00Z","description":"meeting"}`

func TestInternalFailureIsReportedAsServerError(t *testing.T) {
	t.Parallel()

	internal := errors.New("ERROR: relation \"bookings\" does not exist (SQLSTATE 42P01)")
	response := serveError(t, &failingApplication{bookingsErr: internal}, http.MethodPost, "/api/bookings/", bookingBody)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	body := decodeError(t, response)
	if strings.Contains(body.Error, "SQLSTATE") {
		t.Fatalf("error = %q, want the database detail to stay in the log", body.Error)
	}
	if body.Suggestion != nil {
		t.Fatalf("suggestion = %#v, want none", body.Suggestion)
	}
}

func TestValidationFailureIsReportedAsBadRequest(t *testing.T) {
	t.Parallel()

	validation := service.NewValidationError("name is required")
	response := serveError(t, &failingApplication{createUserErr: validation}, http.MethodPost, "/api/users/", `{"name":""}`)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if got := decodeError(t, response).Error; got != "name is required" {
		t.Fatalf("error = %q, want the validation reason", got)
	}
}

func TestMissingResourceIsReportedAsNotFound(t *testing.T) {
	t.Parallel()

	response := serveError(t, &failingApplication{usersErr: service.ErrNotFound}, http.MethodGet, "/api/users/9", "")

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestBookingConflictIsReportedWithSuggestion(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	unavailable := &service.UnavailableError{Suggestion: &service.Suggestion{
		RoomID: 3,
		Start:  start,
		End:    start.Add(time.Hour),
	}}

	response := serveError(t, &failingApplication{bookingsErr: unavailable}, http.MethodPost, "/api/bookings/", bookingBody)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusConflict)
	}
	body := decodeError(t, response)
	if body.Suggestion == nil {
		t.Fatal("suggestion is missing")
	}
	if body.Suggestion.RoomID != 3 {
		t.Fatalf("suggestion room = %d, want 3", body.Suggestion.RoomID)
	}
}

func TestBookingConflictWithoutSuggestionOmitsTheField(t *testing.T) {
	t.Parallel()

	response := serveError(t, &failingApplication{bookingsErr: &service.UnavailableError{}}, http.MethodPost, "/api/bookings/", bookingBody)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusConflict)
	}
	if got := response.Body.String(); strings.Contains(got, "suggestion") {
		t.Fatalf("body = %s, want no suggestion field", got)
	}
}
