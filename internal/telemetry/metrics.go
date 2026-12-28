package telemetry

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"room-booking/internal/config"

	"github.com/VictoriaMetrics/metrics"
	"github.com/rs/zerolog"
)

var httpBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 15}

type roomSnapshot struct {
	total, occupied int64
	updated         time.Time
}

type Metrics struct {
	set             *metrics.Set
	inFlight        *metrics.Gauge
	bookingDuration *metrics.PrometheusHistogram
	roomsMu         sync.RWMutex
	rooms           roomSnapshot
}

func New() *Metrics {
	set := metrics.NewSet()
	set.NewGauge(fmt.Sprintf(`room_booking_build_info{version=%q}`, config.AppVersion()), nil).Set(1)
	m := &Metrics{
		set:      set,
		inFlight: set.NewGauge("room_booking_http_requests_in_flight", nil),
		bookingDuration: set.NewPrometheusHistogramExt("room_booking_booking_duration_seconds",
			[]float64{300, 900, 1800, 3600, 7200, 14400, 28800, 86400}),
	}
	set.RegisterMetricsWriter(func(w io.Writer) { m.writeRooms(w, time.Now()) })
	return m
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	m.set.WritePrometheus(w)
	metrics.WriteGoMetrics(w)
}

func (m *Metrics) RequestStarted() { m.inFlight.Inc() }

func (m *Metrics) RequestFinished(method, route string, status int, duration time.Duration) {
	m.inFlight.Dec()
	switch method {
	case "GET", "HEAD", "POST", "PUT", "DELETE", "CONNECT", "OPTIONS", "TRACE", "PATCH":
	default:
		method = "OTHER"
	}
	m.set.GetOrCreateCounter(fmt.Sprintf(
		`room_booking_http_requests_total{method=%q,route=%q,status="%d"}`, method, route, status)).Inc()
	m.set.GetOrCreatePrometheusHistogramExt(fmt.Sprintf(
		`room_booking_http_request_duration_seconds{method=%q,route=%q,status_class="%dxx"}`,
		method, route, status/100), httpBuckets).Update(duration.Seconds())
}

func (m *Metrics) BookingOperation(operation, mode, outcome string) {
	m.set.GetOrCreateCounter(fmt.Sprintf(
		`room_booking_booking_operations_total{operation=%q,mode=%q,outcome=%q}`, operation, mode, outcome)).Inc()
}

func (m *Metrics) BookingAlternative(operation string, found bool) {
	result := "not_found"
	if found {
		result = "found"
	}
	m.set.GetOrCreateCounter(fmt.Sprintf(
		`room_booking_booking_alternatives_total{operation=%q,result=%q}`, operation, result)).Inc()
}

func (m *Metrics) BookingDuration(duration time.Duration) {
	m.bookingDuration.Update(duration.Seconds())
}

// CollectRooms runs once at startup and then once a minute. Scrapes only read
// the cached snapshot, so a database outage cannot block /metrics.
func (m *Metrics) CollectRooms(ctx context.Context, store interface {
	RoomCounts(context.Context) (total, occupied int64, err error)
}, log zerolog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		err := m.refreshRooms(ctx, store.RoomCounts)
		if err != nil && ctx.Err() == nil {
			log.Error().Err(err).Msg("refresh room metrics")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Metrics) refreshRooms(ctx context.Context, load func(context.Context) (int64, int64, error)) error {
	// Age the snapshot from the start of collection, including query time.
	started := time.Now()
	total, occupied, err := load(ctx)
	if err != nil {
		return err
	}
	m.roomsMu.Lock()
	m.rooms = roomSnapshot{total: total, occupied: occupied, updated: started}
	m.roomsMu.Unlock()
	return nil
}

func (m *Metrics) writeRooms(w io.Writer, now time.Time) {
	m.roomsMu.RLock()
	snapshot := m.rooms
	m.roomsMu.RUnlock()
	if snapshot.updated.IsZero() || now.Sub(snapshot.updated) > 3*time.Minute {
		return
	}
	metrics.WriteGaugeFloat64(w, "room_booking_rooms_total", float64(snapshot.total))
	metrics.WriteGaugeFloat64(w, "room_booking_rooms_occupied", float64(snapshot.occupied))
}
