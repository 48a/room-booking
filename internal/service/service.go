package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"room-booking/internal/domain"
	"room-booking/internal/repository"
)

type Store interface {
	CreateUser(context.Context, domain.User) (domain.User, error)
	GetUser(context.Context, int64) (domain.User, error)
	ListUsers(context.Context) ([]domain.User, error)
	UpdateUser(context.Context, int64, domain.User) (domain.User, error)
	DeleteUser(context.Context, int64) error
	CreateRoom(context.Context, domain.Room) (domain.Room, error)
	GetRoom(context.Context, int64) (domain.Room, error)
	ListRooms(context.Context) ([]domain.Room, error)
	UpdateRoom(context.Context, int64, domain.Room) (domain.Room, error)
	DeleteRoom(context.Context, int64) error
	CreateBooking(context.Context, domain.Booking) (domain.Booking, error)
	GetBooking(context.Context, int64) (domain.Booking, error)
	ListBookings(context.Context) ([]domain.Booking, error)
	UpdateBooking(context.Context, int64, domain.Booking) (domain.Booking, error)
	DeleteBooking(context.Context, int64) error
	AvailableRooms(context.Context, int, int64, time.Time, time.Time) ([]domain.Room, error)
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

func (s *Service) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" {
		return u, errors.New("name is required")
	}
	return s.store.CreateUser(ctx, u)
}
func (s *Service) GetUser(ctx context.Context, id int64) (domain.User, error) {
	return s.store.GetUser(ctx, id)
}
func (s *Service) ListUsers(ctx context.Context) ([]domain.User, error) {
	return s.store.ListUsers(ctx)
}
func (s *Service) UpdateUser(ctx context.Context, id int64, u domain.User) (domain.User, error) {
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" {
		return u, errors.New("name is required")
	}
	return s.store.UpdateUser(ctx, id, u)
}
func (s *Service) DeleteUser(ctx context.Context, id int64) error { return s.store.DeleteUser(ctx, id) }
func (s *Service) CreateRoom(ctx context.Context, r domain.Room) (domain.Room, error) {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || r.Capacity < 1 {
		return r, errors.New("name and positive capacity are required")
	}
	return s.store.CreateRoom(ctx, r)
}
func (s *Service) GetRoom(ctx context.Context, id int64) (domain.Room, error) {
	return s.store.GetRoom(ctx, id)
}
func (s *Service) ListRooms(ctx context.Context) ([]domain.Room, error) {
	return s.store.ListRooms(ctx)
}
func (s *Service) UpdateRoom(ctx context.Context, id int64, r domain.Room) (domain.Room, error) {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || r.Capacity < 1 {
		return r, errors.New("name and positive capacity are required")
	}
	return s.store.UpdateRoom(ctx, id, r)
}
func (s *Service) DeleteRoom(ctx context.Context, id int64) error { return s.store.DeleteRoom(ctx, id) }

type CreateBookingInput struct {
	RoomID      *int64    `json:"room_id"`
	UserID      int64     `json:"user_id"`
	Capacity    *int      `json:"capacity"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Description string    `json:"description"`
}
type UnavailableError struct{ Suggestion *domain.Suggestion }

func (e *UnavailableError) Error() string { return "room is unavailable" }

func (s *Service) CreateBooking(ctx context.Context, in CreateBookingInput) (domain.Booking, error) {
	b := domain.Booking{UserID: in.UserID, StartTime: in.StartTime, EndTime: in.EndTime, Description: strings.TrimSpace(in.Description)}
	if err := validBooking(b); err != nil {
		return b, err
	}
	if _, err := s.store.GetUser(ctx, b.UserID); err != nil {
		return b, err
	}
	if in.RoomID != nil {
		return s.forRoom(ctx, b, *in.RoomID)
	}
	if in.Capacity == nil || *in.Capacity < 1 {
		return b, errors.New("room_id or positive capacity is required")
	}
	rooms, err := s.store.AvailableRooms(ctx, *in.Capacity, 0, b.StartTime, b.EndTime)
	if err != nil {
		return b, err
	}
	for _, room := range rooms {
		b.RoomID = room.ID
		created, err := s.store.CreateBooking(ctx, b)
		if !errors.Is(err, repository.ErrConflict) {
			return created, err
		}
	}
	return b, &UnavailableError{}
}
func (s *Service) forRoom(ctx context.Context, b domain.Booking, roomID int64) (domain.Booking, error) {
	room, err := s.store.GetRoom(ctx, roomID)
	if err != nil {
		return b, err
	}
	b.RoomID = roomID
	created, err := s.store.CreateBooking(ctx, b)
	if !errors.Is(err, repository.ErrConflict) {
		return created, err
	}
	rooms, findErr := s.store.AvailableRooms(ctx, room.Capacity, roomID, b.StartTime, b.EndTime)
	if findErr != nil {
		return b, findErr
	}
	var suggestion *domain.Suggestion
	if len(rooms) > 0 {
		suggestion = &domain.Suggestion{RoomID: rooms[0].ID, Start: b.StartTime, End: b.EndTime}
	}
	return b, &UnavailableError{Suggestion: suggestion}
}
func (s *Service) GetBooking(ctx context.Context, id int64) (domain.Booking, error) {
	return s.store.GetBooking(ctx, id)
}
func (s *Service) ListBookings(ctx context.Context) ([]domain.Booking, error) {
	return s.store.ListBookings(ctx)
}
func (s *Service) UpdateBooking(ctx context.Context, id int64, b domain.Booking) (domain.Booking, error) {
	if err := validBooking(b); err != nil {
		return b, err
	}
	if _, err := s.store.GetUser(ctx, b.UserID); err != nil {
		return b, err
	}
	if _, err := s.store.GetRoom(ctx, b.RoomID); err != nil {
		return b, err
	}
	return s.store.UpdateBooking(ctx, id, b)
}
func (s *Service) DeleteBooking(ctx context.Context, id int64) error {
	return s.store.DeleteBooking(ctx, id)
}
func validBooking(b domain.Booking) error {
	if b.UserID < 1 {
		return errors.New("user_id is required")
	}
	if b.EndTime.IsZero() || b.StartTime.IsZero() || !b.EndTime.After(b.StartTime) {
		return fmt.Errorf("end_time must be after start_time")
	}
	return nil
}
