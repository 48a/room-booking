package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"room-booking/internal/domain"
	"room-booking/internal/telemetry"
)

var errStore = errors.New("store is down")

// storeStub records the booking attempts and answers with canned data. Rooms are
// returned in the order the tests provide, the store contract being "sorted by
// capacity".
type storeStub struct {
	users         map[int64]domain.User
	rooms         map[int64]domain.Room
	available     []domain.Room
	availableErr  error
	createdErr    error
	updateErr     error
	getUserErr    error
	getRoomErr    error
	createAttempt []domain.Booking
	suggestFor    []int64
}

func newStoreStub() *storeStub {
	return &storeStub{
		users: map[int64]domain.User{1: {ID: 1, Name: "Anna"}},
		rooms: map[int64]domain.Room{1: {ID: 1, Name: "Small", Capacity: 4}},
	}
}

func (s *storeStub) CreateUser(context.Context, domain.User) (domain.User, error) {
	return domain.User{}, errStore
}
func (s *storeStub) GetUser(_ context.Context, id int64) (domain.User, error) {
	if s.getUserErr != nil {
		return domain.User{}, s.getUserErr
	}
	user, ok := s.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return user, nil
}
func (s *storeStub) ListUsers(context.Context) ([]domain.User, error) {
	return nil, errStore
}
func (s *storeStub) UpdateUser(context.Context, int64, domain.User) (domain.User, error) {
	return domain.User{}, errStore
}
func (s *storeStub) DeleteUser(context.Context, int64) error { return errStore }

func (s *storeStub) CreateRoom(context.Context, domain.Room) (domain.Room, error) {
	return domain.Room{}, errStore
}
func (s *storeStub) GetRoom(_ context.Context, id int64) (domain.Room, error) {
	if s.getRoomErr != nil {
		return domain.Room{}, s.getRoomErr
	}
	room, ok := s.rooms[id]
	if !ok {
		return domain.Room{}, domain.ErrNotFound
	}
	return room, nil
}
func (s *storeStub) ListRooms(context.Context) ([]domain.Room, error) { return nil, errStore }
func (s *storeStub) UpdateRoom(context.Context, int64, domain.Room) (domain.Room, error) {
	return domain.Room{}, errStore
}
func (s *storeStub) DeleteRoom(context.Context, int64) error { return errStore }

func (s *storeStub) CreateBooking(_ context.Context, b domain.Booking) (domain.Booking, error) {
	s.createAttempt = append(s.createAttempt, b)
	if s.createdErr != nil {
		return domain.Booking{}, s.createdErr
	}
	b.ID = int64(len(s.createAttempt))
	return b, nil
}
func (s *storeStub) GetBooking(_ context.Context, id int64) (domain.Booking, error) {
	if s.updateErr != nil {
		return domain.Booking{}, s.updateErr
	}
	return domain.Booking{ID: id}, nil
}
func (s *storeStub) ListBookings(context.Context) ([]domain.Booking, error) { return nil, errStore }
func (s *storeStub) UpdateBooking(_ context.Context, id int64, b domain.Booking) (domain.Booking, error) {
	if s.updateErr != nil {
		return domain.Booking{}, s.updateErr
	}
	b.ID = id
	return b, nil
}
func (s *storeStub) DeleteBooking(context.Context, int64) error { return errStore }

func (s *storeStub) AvailableRooms(_ context.Context, _ int, exceptID int64, _, _ time.Time) ([]domain.Room, error) {
	s.suggestFor = append(s.suggestFor, exceptID)
	if s.availableErr != nil {
		return nil, s.availableErr
	}
	rooms := make([]domain.Room, 0, len(s.available))
	for _, room := range s.available {
		if room.ID != exceptID {
			rooms = append(rooms, room)
		}
	}
	return rooms, nil
}

func bookingWindow() (time.Time, time.Time) {
	start := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	return start, start.Add(time.Hour)
}

func capacityOf(value int) *int { return &value }

func TestCreateBookingRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	cases := []struct {
		name  string
		input CreateBookingInput
	}{
		{name: "missing user", input: CreateBookingInput{Capacity: capacityOf(2), StartTime: start, EndTime: end}},
		{name: "end before start", input: CreateBookingInput{UserID: 1, Capacity: capacityOf(2), StartTime: end, EndTime: start}},
		{name: "missing room and capacity", input: CreateBookingInput{UserID: 1, StartTime: start, EndTime: end}},
		{name: "zero capacity", input: CreateBookingInput{UserID: 1, Capacity: capacityOf(0), StartTime: start, EndTime: end}},
		{name: "non positive room", input: CreateBookingInput{UserID: 1, RoomID: int64Ptr(0), StartTime: start, EndTime: end}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store := newStoreStub()
			_, err := New(store, telemetry.New()).CreateBooking(context.Background(), testCase.input)

			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want a validation error", err)
			}
			if len(store.createAttempt) != 0 {
				t.Fatalf("created %d bookings, want none", len(store.createAttempt))
			}
		})
	}
}

func TestCreateBookingRejectsUnknownUser(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	_, err := New(store, telemetry.New()).CreateBooking(context.Background(), CreateBookingInput{
		UserID:    77,
		Capacity:  capacityOf(2),
		StartTime: start,
		EndTime:   end,
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestCreateBookingPicksSmallestAvailableRoom(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	store.available = []domain.Room{{ID: 1, Capacity: 4}, {ID: 2, Capacity: 8}}

	booking, err := New(store, telemetry.New()).CreateBooking(context.Background(), CreateBookingInput{
		UserID:    1,
		Capacity:  capacityOf(2),
		StartTime: start,
		EndTime:   end,
	})

	if err != nil {
		t.Fatalf("CreateBooking returned %v", err)
	}
	if booking.RoomID != 1 {
		t.Fatalf("room = %d, want the smallest room 1", booking.RoomID)
	}
}

func TestCreateBookingRetriesNextRoomOnConflict(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	store.available = []domain.Room{{ID: 1, Capacity: 4}, {ID: 2, Capacity: 8}}
	failing := &conflictOnceStore{storeStub: store}

	booking, err := New(failing, telemetry.New()).CreateBooking(context.Background(), CreateBookingInput{
		UserID:    1,
		Capacity:  capacityOf(2),
		StartTime: start,
		EndTime:   end,
	})

	if err != nil {
		t.Fatalf("CreateBooking returned %v", err)
	}
	if booking.RoomID != 2 {
		t.Fatalf("room = %d, want the retry to land on room 2", booking.RoomID)
	}
	if len(store.createAttempt) != 2 {
		t.Fatalf("attempts = %d, want 2", len(store.createAttempt))
	}
}

func TestCreateBookingReportsUnavailableWhenEveryRoomIsBusy(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	store.available = []domain.Room{{ID: 1, Capacity: 4}}
	busy := &conflictOnceStore{storeStub: store}

	_, err := New(busy, telemetry.New()).CreateBooking(context.Background(), CreateBookingInput{
		UserID:    1,
		Capacity:  capacityOf(2),
		StartTime: start,
		EndTime:   end,
	})

	var unavailable *UnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("error = %v, want UnavailableError", err)
	}
}

func TestCreateBookingByRoomSuggestsAlternative(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	store.rooms[1] = domain.Room{ID: 1, Name: "Small", Capacity: 4}
	store.available = []domain.Room{{ID: 1, Capacity: 4}, {ID: 2, Capacity: 8}}
	busy := &conflictOnceStore{storeStub: store}

	_, err := New(busy, telemetry.New()).CreateBooking(context.Background(), CreateBookingInput{
		UserID:    1,
		RoomID:    int64Ptr(1),
		StartTime: start,
		EndTime:   end,
	})

	var unavailable *UnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("error = %v, want UnavailableError", err)
	}
	if unavailable.Suggestion == nil {
		t.Fatal("suggestion is missing")
	}
	if unavailable.Suggestion.RoomID != 2 {
		t.Fatalf("suggestion room = %d, want 2", unavailable.Suggestion.RoomID)
	}
	if !unavailable.Suggestion.Start.Equal(start) || !unavailable.Suggestion.End.Equal(end) {
		t.Fatalf("suggestion period = %v - %v, want the requested one", unavailable.Suggestion.Start, unavailable.Suggestion.End)
	}
}

func TestCreateBookingReportsInternalErrorWhenSuggestionLookupFails(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	store.availableErr = errStore
	busy := &conflictOnceStore{storeStub: store}

	_, err := New(busy, telemetry.New()).CreateBooking(context.Background(), CreateBookingInput{
		UserID:    1,
		RoomID:    int64Ptr(1),
		StartTime: start,
		EndTime:   end,
	})

	var unavailable *UnavailableError
	var validation *ValidationError
	if errors.As(err, &unavailable) || errors.As(err, &validation) || !errors.Is(err, errStore) {
		t.Fatalf("error = %v, want the underlying store error to stay internal", err)
	}
}

func TestUpdateBookingReportsConflictAsUnavailable(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	store.updateErr = domain.ErrBookingConflict
	store.available = []domain.Room{{ID: 1, Capacity: 4}, {ID: 2, Capacity: 8}}

	_, err := New(store, telemetry.New()).UpdateBooking(context.Background(), 5, Booking{
		RoomID:    1,
		UserID:    1,
		StartTime: start,
		EndTime:   end,
	})

	var unavailable *UnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("error = %v, want UnavailableError", err)
	}
	if unavailable.Suggestion == nil || unavailable.Suggestion.RoomID != 2 {
		t.Fatalf("suggestion = %#v, want room 2", unavailable.Suggestion)
	}
}

func TestUpdateBookingRequiresRoom(t *testing.T) {
	t.Parallel()

	start, end := bookingWindow()
	store := newStoreStub()
	_, err := New(store, telemetry.New()).UpdateBooking(context.Background(), 5, Booking{UserID: 1, StartTime: start, EndTime: end})

	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want a validation error", err)
	}
}

func TestValidationErrorsCoverEntities(t *testing.T) {
	t.Parallel()

	application := New(newStoreStub(), telemetry.New())
	cases := []struct {
		name string
		call func() error
	}{
		{name: "empty user name", call: func() error {
			_, err := application.CreateUser(context.Background(), User{Name: "  "})
			return err
		}},
		{name: "empty room name", call: func() error {
			_, err := application.CreateRoom(context.Background(), Room{Name: " ", Capacity: 4})
			return err
		}},
		{name: "room capacity below one", call: func() error {
			_, err := application.CreateRoom(context.Background(), Room{Name: "Room", Capacity: 0})
			return err
		}},
		{name: "unknown user update", call: func() error {
			_, err := application.UpdateUser(context.Background(), 1, User{Name: ""})
			return err
		}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var validation *ValidationError
			if err := testCase.call(); !errors.As(err, &validation) {
				t.Fatalf("error = %v, want a validation error", err)
			}
		})
	}
}

func TestStoreErrorKeepsInternalFailuresUntyped(t *testing.T) {
	t.Parallel()

	if err := storeError(errStore); !errors.Is(err, errStore) {
		t.Fatalf("error = %v, want the original store failure", err)
	}
	if err := storeError(nil); err != nil {
		t.Fatalf("error = %v, want nil for a successful call", err)
	}
	var unavailable *UnavailableError
	if err := storeError(domain.ErrBookingConflict); !errors.As(err, &unavailable) {
		t.Fatalf("error = %v, want UnavailableError", err)
	}
}

func int64Ptr(value int64) *int64 { return &value }

// conflictOnceStore fails the first CreateBooking call with the store conflict
// sentinel, which is how the database reports a rejected overlap.
type conflictOnceStore struct {
	*storeStub
	conflicted bool
}

func (s *conflictOnceStore) CreateBooking(ctx context.Context, b domain.Booking) (domain.Booking, error) {
	if !s.conflicted {
		s.conflicted = true
		s.createAttempt = append(s.createAttempt, b)
		return domain.Booking{}, domain.ErrBookingConflict
	}
	return s.storeStub.CreateBooking(ctx, b)
}
