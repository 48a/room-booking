package service

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"room-booking/internal/domain"
	"room-booking/internal/telemetry"
)

func metricsText(m *telemetry.Metrics) string {
	response := httptest.NewRecorder()
	m.ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	return response.Body.String()
}

func TestBookingMetrics(t *testing.T) {
	start, end := bookingWindow()
	for _, outcome := range []string{"success", "validation_error", "not_found", "unavailable", "internal_error"} {
		t.Run(outcome, func(t *testing.T) {
			store := newStoreStub()
			input := CreateBookingInput{RoomID: int64Ptr(1), UserID: 1, StartTime: start, EndTime: end}
			switch outcome {
			case "validation_error":
				input.EndTime = start
			case "not_found":
				input.UserID = 99
			case "unavailable":
				store.createdErr = domain.ErrBookingConflict
			case "internal_error":
				store.createdErr = errStore
			}
			m := telemetry.New()
			_, _ = New(store, m).CreateBooking(context.Background(), input)
			body := metricsText(m)
			want := fmt.Sprintf(`room_booking_booking_operations_total{operation="create",mode="explicit",outcome=%q} 1`, outcome)
			if !strings.Contains(body, want) {
				t.Fatalf("missing %s in %s", want, body)
			}
			count := 0
			if outcome == "success" {
				count = 1
			}
			if !strings.Contains(body, fmt.Sprintf("room_booking_booking_duration_seconds_count %d\n", count)) {
				t.Fatalf("unexpected duration count: %s", body)
			}
		})
	}
}

func TestAutoRetryCountsOneOperation(t *testing.T) {
	store := &conflictOnceStore{storeStub: newStoreStub()}
	store.available = []domain.Room{{ID: 1, Capacity: 4}, {ID: 2, Capacity: 8}}
	m := telemetry.New()
	start, end := bookingWindow()
	_, err := New(store, m).CreateBooking(context.Background(), CreateBookingInput{
		UserID: 1, Capacity: capacityOf(2), StartTime: start, EndTime: end,
	})
	if err != nil || len(store.createAttempt) != 2 {
		t.Fatalf("attempts = %d, error = %v", len(store.createAttempt), err)
	}
	body := metricsText(m)
	if !strings.Contains(body, `room_booking_booking_operations_total{operation="create",mode="auto",outcome="success"} 1`) ||
		strings.Contains(body, `outcome="unavailable"`) || strings.Contains(body, "room_booking_booking_alternatives_total") {
		t.Fatalf("unexpected retry metrics: %s", body)
	}
}

func TestAlternativeMetrics(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		for _, result := range []string{"found", "not_found", "error"} {
			t.Run(operation+"/"+result, func(t *testing.T) {
				store := newStoreStub()
				store.createdErr, store.updateErr = domain.ErrBookingConflict, domain.ErrBookingConflict
				switch result {
				case "found":
					store.available = []domain.Room{{ID: 2, Capacity: 8}}
				case "error":
					store.availableErr = errStore
				}
				m := telemetry.New()
				application := New(store, m)
				start, end := bookingWindow()
				if operation == "create" {
					_, _ = application.CreateBooking(context.Background(), CreateBookingInput{
						RoomID: int64Ptr(1), UserID: 1, StartTime: start, EndTime: end,
					})
				} else {
					_, _ = application.UpdateBooking(context.Background(), 1, Booking{
						RoomID: 1, UserID: 1, StartTime: start, EndTime: end,
					})
				}
				body := metricsText(m)
				if result == "error" {
					if strings.Contains(body, "room_booking_booking_alternatives_total") || !strings.Contains(body, `outcome="internal_error"`) {
						t.Fatalf("lookup error counted as unavailable: %s", body)
					}
				} else if !strings.Contains(body, fmt.Sprintf(`room_booking_booking_alternatives_total{operation=%q,result=%q} 1`, operation, result)) {
					t.Fatalf("missing alternative result: %s", body)
				}
			})
		}
	}
}

type deleteStore struct {
	*storeStub
	err error
}

func (s *deleteStore) DeleteBooking(context.Context, int64) error { return s.err }

func TestUpdateAndDeleteDoNotObserveDuration(t *testing.T) {
	m := telemetry.New()
	store := &deleteStore{storeStub: newStoreStub()}
	application := New(store, m)
	start, end := bookingWindow()
	_, err := application.UpdateBooking(context.Background(), 1, Booking{RoomID: 1, UserID: 1, StartTime: start, EndTime: end})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{nil, domain.ErrNotFound, errStore} {
		store.err = err
		_ = application.DeleteBooking(context.Background(), 1)
	}
	body := metricsText(m)
	for _, operation := range []string{"update", "delete"} {
		if !strings.Contains(body, fmt.Sprintf(`room_booking_booking_operations_total{operation=%q,mode="not_applicable",outcome="success"} 1`, operation)) {
			t.Fatalf("missing successful %s: %s", operation, body)
		}
	}
	if !strings.Contains(body, "room_booking_booking_duration_seconds_count 0\n") {
		t.Fatal("updates and deletes must not add duration observations")
	}
}
