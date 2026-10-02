package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"room-booking/internal/domain"
)

var ErrNotFound = domain.ErrNotFound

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

type Service struct {
	store Store
}

func New(store Store) *Service {
	return &Service{store: store}
}

// These types form the application boundary. They have no transport
// serialization details, so the API is independent from the domain package.
type User struct {
	ID   int64
	Name string
}

type Room struct {
	ID       int64
	Name     string
	Capacity int
}

type Booking struct {
	ID          int64
	RoomID      int64
	UserID      int64
	StartTime   time.Time
	EndTime     time.Time
	Description string
}

type Suggestion struct {
	RoomID int64
	Start  time.Time
	End    time.Time
}

type CreateBookingInput struct {
	RoomID      *int64
	UserID      int64
	Capacity    *int
	StartTime   time.Time
	EndTime     time.Time
	Description string
}

type UnavailableError struct {
	Suggestion *Suggestion
}

func (e *UnavailableError) Error() string {
	return "room is unavailable"
}

func (s *Service) CreateUser(ctx context.Context, user User) (User, error) {
	user.Name = strings.TrimSpace(user.Name)
	if user.Name == "" {
		return user, errors.New("name is required")
	}

	created, err := s.store.CreateUser(ctx, domain.User{Name: user.Name})
	return userFromDomain(created), storeError(err)
}

func (s *Service) GetUser(ctx context.Context, id int64) (User, error) {
	user, err := s.store.GetUser(ctx, id)
	return userFromDomain(user), storeError(err)
}

func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	users, err := s.store.ListUsers(ctx)
	return usersFromDomain(users), storeError(err)
}

func (s *Service) UpdateUser(ctx context.Context, id int64, user User) (User, error) {
	user.Name = strings.TrimSpace(user.Name)
	if user.Name == "" {
		return user, errors.New("name is required")
	}

	updated, err := s.store.UpdateUser(ctx, id, domain.User{Name: user.Name})
	return userFromDomain(updated), storeError(err)
}

func (s *Service) DeleteUser(ctx context.Context, id int64) error {
	return storeError(s.store.DeleteUser(ctx, id))
}

func (s *Service) CreateRoom(ctx context.Context, room Room) (Room, error) {
	room.Name = strings.TrimSpace(room.Name)
	if room.Name == "" || room.Capacity < 1 {
		return room, errors.New("name and positive capacity are required")
	}

	created, err := s.store.CreateRoom(ctx, domain.Room{Name: room.Name, Capacity: room.Capacity})
	return roomFromDomain(created), storeError(err)
}

func (s *Service) GetRoom(ctx context.Context, id int64) (Room, error) {
	room, err := s.store.GetRoom(ctx, id)
	return roomFromDomain(room), storeError(err)
}

func (s *Service) ListRooms(ctx context.Context) ([]Room, error) {
	rooms, err := s.store.ListRooms(ctx)
	return roomsFromDomain(rooms), storeError(err)
}

func (s *Service) UpdateRoom(ctx context.Context, id int64, room Room) (Room, error) {
	room.Name = strings.TrimSpace(room.Name)
	if room.Name == "" || room.Capacity < 1 {
		return room, errors.New("name and positive capacity are required")
	}

	updated, err := s.store.UpdateRoom(ctx, id, domain.Room{Name: room.Name, Capacity: room.Capacity})
	return roomFromDomain(updated), storeError(err)
}

func (s *Service) DeleteRoom(ctx context.Context, id int64) error {
	return storeError(s.store.DeleteRoom(ctx, id))
}

func (s *Service) CreateBooking(ctx context.Context, input CreateBookingInput) (Booking, error) {
	booking := domain.Booking{
		UserID:      input.UserID,
		StartTime:   input.StartTime,
		EndTime:     input.EndTime,
		Description: strings.TrimSpace(input.Description),
	}
	if err := validBooking(booking); err != nil {
		return bookingFromDomain(booking), err
	}
	if _, err := s.store.GetUser(ctx, booking.UserID); err != nil {
		return bookingFromDomain(booking), storeError(err)
	}
	if input.RoomID != nil {
		return s.createBookingForRoom(ctx, booking, *input.RoomID)
	}
	if input.Capacity == nil || *input.Capacity < 1 {
		return bookingFromDomain(booking), errors.New("room_id or positive capacity is required")
	}

	rooms, err := s.store.AvailableRooms(ctx, *input.Capacity, 0, booking.StartTime, booking.EndTime)
	if err != nil {
		return bookingFromDomain(booking), storeError(err)
	}
	for _, room := range rooms {
		booking.RoomID = room.ID
		created, createErr := s.store.CreateBooking(ctx, booking)
		if !errors.Is(createErr, domain.ErrBookingConflict) {
			return bookingFromDomain(created), storeError(createErr)
		}
	}

	return bookingFromDomain(booking), &UnavailableError{}
}

func (s *Service) createBookingForRoom(ctx context.Context, booking domain.Booking, roomID int64) (Booking, error) {
	room, err := s.store.GetRoom(ctx, roomID)
	if err != nil {
		return bookingFromDomain(booking), storeError(err)
	}

	booking.RoomID = roomID
	created, err := s.store.CreateBooking(ctx, booking)
	if !errors.Is(err, domain.ErrBookingConflict) {
		return bookingFromDomain(created), storeError(err)
	}

	rooms, err := s.store.AvailableRooms(ctx, room.Capacity, roomID, booking.StartTime, booking.EndTime)
	if err != nil {
		return bookingFromDomain(booking), storeError(err)
	}

	var suggestion *Suggestion
	if len(rooms) > 0 {
		suggestion = &Suggestion{RoomID: rooms[0].ID, Start: booking.StartTime, End: booking.EndTime}
	}

	return bookingFromDomain(booking), &UnavailableError{Suggestion: suggestion}
}

func (s *Service) GetBooking(ctx context.Context, id int64) (Booking, error) {
	booking, err := s.store.GetBooking(ctx, id)
	return bookingFromDomain(booking), storeError(err)
}

func (s *Service) ListBookings(ctx context.Context) ([]Booking, error) {
	bookings, err := s.store.ListBookings(ctx)
	return bookingsFromDomain(bookings), storeError(err)
}

func (s *Service) UpdateBooking(ctx context.Context, id int64, booking Booking) (Booking, error) {
	domainBooking := booking.toDomain()
	domainBooking.Description = strings.TrimSpace(domainBooking.Description)
	if err := validBooking(domainBooking); err != nil {
		return bookingFromDomain(domainBooking), err
	}
	if _, err := s.store.GetUser(ctx, domainBooking.UserID); err != nil {
		return bookingFromDomain(domainBooking), storeError(err)
	}
	if _, err := s.store.GetRoom(ctx, domainBooking.RoomID); err != nil {
		return bookingFromDomain(domainBooking), storeError(err)
	}

	updated, err := s.store.UpdateBooking(ctx, id, domainBooking)
	return bookingFromDomain(updated), storeError(err)
}

func (s *Service) DeleteBooking(ctx context.Context, id int64) error {
	return storeError(s.store.DeleteBooking(ctx, id))
}

func validBooking(booking domain.Booking) error {
	if booking.UserID < 1 {
		return errors.New("user_id is required")
	}
	if booking.EndTime.IsZero() || booking.StartTime.IsZero() || !booking.EndTime.After(booking.StartTime) {
		return fmt.Errorf("end_time must be after start_time")
	}
	return nil
}

func storeError(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

func userFromDomain(user domain.User) User {
	return User{ID: user.ID, Name: user.Name}
}

func usersFromDomain(users []domain.User) []User {
	result := make([]User, len(users))
	for index, user := range users {
		result[index] = userFromDomain(user)
	}
	return result
}

func roomFromDomain(room domain.Room) Room {
	return Room{ID: room.ID, Name: room.Name, Capacity: room.Capacity}
}

func roomsFromDomain(rooms []domain.Room) []Room {
	result := make([]Room, len(rooms))
	for index, room := range rooms {
		result[index] = roomFromDomain(room)
	}
	return result
}

func bookingFromDomain(booking domain.Booking) Booking {
	return Booking{
		ID:          booking.ID,
		RoomID:      booking.RoomID,
		UserID:      booking.UserID,
		StartTime:   booking.StartTime,
		EndTime:     booking.EndTime,
		Description: booking.Description,
	}
}

func bookingsFromDomain(bookings []domain.Booking) []Booking {
	result := make([]Booking, len(bookings))
	for index, booking := range bookings {
		result[index] = bookingFromDomain(booking)
	}
	return result
}

func (booking Booking) toDomain() domain.Booking {
	return domain.Booking{
		ID:          booking.ID,
		RoomID:      booking.RoomID,
		UserID:      booking.UserID,
		StartTime:   booking.StartTime,
		EndTime:     booking.EndTime,
		Description: booking.Description,
	}
}
