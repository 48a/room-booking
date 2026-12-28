package telemetry

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildInfo(t *testing.T) {
	for _, tc := range []struct{ version, want string }{
		{"v1.2.3-rc.1+abc", `room_booking_build_info{version="v1.2.3-rc.1+abc"} 1`},
		{"", `room_booking_build_info{version="dev"} 1`},
	} {
		t.Setenv("APP_VERSION", tc.version)
		response := httptest.NewRecorder()
		New().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
		body := response.Body.String()
		if strings.Count(body, "room_booking_build_info{") != 1 || !strings.Contains(body, tc.want+"\n") {
			t.Errorf("APP_VERSION=%q: expected a single %s in %s", tc.version, tc.want, body)
		}
	}
}

func TestRoomSnapshotFreshness(t *testing.T) {
	m := New()
	var out bytes.Buffer
	m.writeRooms(&out, time.Now())
	if out.Len() != 0 {
		t.Fatal("uninitialized snapshot must be absent")
	}
	err := m.refreshRooms(context.Background(), func(context.Context) (int64, int64, error) {
		return 4, 2, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.writeRooms(&out, time.Now())
	if got := out.String(); !strings.Contains(got, "room_booking_rooms_total 4\n") ||
		!strings.Contains(got, "room_booking_rooms_occupied 2\n") {
		t.Fatalf("unexpected snapshot: %s", got)
	}
	updated := m.rooms.updated
	err = m.refreshRooms(context.Background(), func(context.Context) (int64, int64, error) {
		return 0, 0, errors.New("database down")
	})
	if err == nil || m.rooms.updated != updated {
		t.Fatal("failed collection must preserve the previous snapshot and timestamp")
	}
	out.Reset()
	m.writeRooms(&out, updated.Add(3*time.Minute+time.Nanosecond))
	if out.Len() != 0 {
		t.Fatal("stale snapshot must be absent")
	}
	response := httptest.NewRecorder()
	m.ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	if response.Code != 200 {
		t.Fatal("scrape must still work after database failure")
	}
}

func TestConcurrentRequestsAndScrapes(t *testing.T) {
	m := New()
	var group sync.WaitGroup
	for range 50 {
		group.Go(func() {
			m.RequestStarted()
			m.RequestFinished("GET", "/api/bookings/", 200, time.Millisecond)
			m.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/metrics", nil))
		})
	}
	group.Wait()
	response := httptest.NewRecorder()
	m.ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()
	for _, want := range []string{
		"room_booking_http_requests_in_flight 0\n",
		`room_booking_http_requests_total{method="GET",route="/api/bookings/",status="200"} 50`,
		`room_booking_http_request_duration_seconds_count{method="GET",route="/api/bookings/",status_class="2xx"} 50`,
		`le="+Inf"`,
		"go_goroutines ",
		"go_memstats_heap_alloc_bytes ",
		"go_gc_duration_seconds_count ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "room_booking_") && strings.Contains(line, "vmrange=") {
			t.Fatal("unexpected application histogram format")
		}
	}
}
