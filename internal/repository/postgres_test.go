package repository

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"room-booking/migrations"
)

// Uses an isolated schema; existing application data is never modified.
func TestRoomCounts(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	schema := fmt.Sprintf("room_metrics_test_%d", time.Now().UnixNano())
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	params := u.Query()
	params.Set("search_path", schema+",public")
	u.RawQuery = params.Encode()
	store, err := New(ctx, u.String(), Options{QueryTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := store.pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	sql, err := migrations.FS.ReadFile("000001_init.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	assertCounts := func(wantTotal, wantOccupied int64) {
		t.Helper()
		total, occupied, err := store.RoomCounts(ctx)
		if err != nil || total != wantTotal || occupied != wantOccupied {
			t.Fatalf("RoomCounts = (%d, %d, %v), want (%d, %d, nil)", total, occupied, err, wantTotal, wantOccupied)
		}
	}
	assertCounts(0, 0)
	_, err = store.pool.Exec(ctx, `
		INSERT INTO users(id,name) VALUES (1,'Metrics test');
		INSERT INTO rooms(id,name,capacity) VALUES
			(1,'Current',4), (2,'Future',4), (3,'Ended',4), (4,'Boundary',4);
		INSERT INTO bookings(room_id,user_id,start_time,end_time) VALUES
			(1,1,CURRENT_TIMESTAMP-interval '1 hour',CURRENT_TIMESTAMP+interval '1 hour'),
			(2,1,CURRENT_TIMESTAMP+interval '1 hour',CURRENT_TIMESTAMP+interval '2 hours'),
			(3,1,CURRENT_TIMESTAMP-interval '2 hours',CURRENT_TIMESTAMP-interval '1 hour'),
			(4,1,CURRENT_TIMESTAMP-interval '1 hour',CURRENT_TIMESTAMP);
	`)
	if err != nil {
		t.Fatal(err)
	}
	assertCounts(4, 1)
	if _, err := store.pool.Exec(ctx, `DELETE FROM rooms WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	assertCounts(3, 0)
	if _, err := store.pool.Exec(ctx, `
		INSERT INTO bookings(room_id,user_id,start_time,end_time)
		VALUES (2,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP+interval '30 minutes')`); err != nil {
		t.Fatal(err)
	}
	assertCounts(3, 1)
	if _, err := store.pool.Exec(ctx, `DELETE FROM users WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	assertCounts(3, 0)
}
