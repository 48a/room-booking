package domain

import (
	"errors"
	"time"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrBookingConflict = errors.New("booking conflicts with an existing booking")
)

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
