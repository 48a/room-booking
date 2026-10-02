package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"room-booking/internal/service"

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

func TestCreateUserPassesRequestContextToApplication(t *testing.T) {
	t.Parallel()

	application := &applicationStub{}
	router := NewRouter(application, zerolog.Nop())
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

	router := NewRouter(&applicationStub{}, zerolog.Nop())
	request := httptest.NewRequest(http.MethodPost, "/api/users/", strings.NewReader(`{"name":"Anna","role":"admin"}`))
	response := httptest.NewRecorder()

	router.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}
