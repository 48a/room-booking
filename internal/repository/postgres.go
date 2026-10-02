package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"room-booking/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("booking conflicts with an existing booking")

type Postgres struct{ pool *pgxpool.Pool }

func New(ctx context.Context, url string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if _, err = pool.Exec(ctx, migrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("run migration: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() { p.pool.Close() }

func (p *Postgres) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	err := p.pool.QueryRow(ctx, `INSERT INTO users(name) VALUES ($1) RETURNING id`, u.Name).Scan(&u.ID)
	return u, err
}
func (p *Postgres) GetUser(ctx context.Context, id int64) (domain.User, error) {
	var u domain.User
	err := p.pool.QueryRow(ctx, `SELECT id,name FROM users WHERE id=$1`, id).Scan(&u.ID, &u.Name)
	return u, missing(err)
}
func (p *Postgres) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := p.pool.Query(ctx, `SELECT id,name FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.User{}
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, err
		}
		items = append(items, u)
	}
	return items, rows.Err()
}
func (p *Postgres) UpdateUser(ctx context.Context, id int64, u domain.User) (domain.User, error) {
	err := p.pool.QueryRow(ctx, `UPDATE users SET name=$2 WHERE id=$1 RETURNING id`, id, u.Name).Scan(&u.ID)
	u.Name = strings.TrimSpace(u.Name)
	return u, missing(err)
}
func (p *Postgres) DeleteUser(ctx context.Context, id int64) error {
	return deleteOne(ctx, p.pool, `DELETE FROM users WHERE id=$1`, id)
}

func (p *Postgres) CreateRoom(ctx context.Context, r domain.Room) (domain.Room, error) {
	err := p.pool.QueryRow(ctx, `INSERT INTO rooms(name,capacity) VALUES($1,$2) RETURNING id`, r.Name, r.Capacity).Scan(&r.ID)
	return r, err
}
func (p *Postgres) GetRoom(ctx context.Context, id int64) (domain.Room, error) {
	var r domain.Room
	err := p.pool.QueryRow(ctx, `SELECT id,name,capacity FROM rooms WHERE id=$1`, id).Scan(&r.ID, &r.Name, &r.Capacity)
	return r, missing(err)
}
func (p *Postgres) ListRooms(ctx context.Context) ([]domain.Room, error) {
	rows, err := p.pool.Query(ctx, `SELECT id,name,capacity FROM rooms ORDER BY capacity,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Room{}
	for rows.Next() {
		var r domain.Room
		if err := rows.Scan(&r.ID, &r.Name, &r.Capacity); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}
func (p *Postgres) UpdateRoom(ctx context.Context, id int64, r domain.Room) (domain.Room, error) {
	err := p.pool.QueryRow(ctx, `UPDATE rooms SET name=$2,capacity=$3 WHERE id=$1 RETURNING id`, id, r.Name, r.Capacity).Scan(&r.ID)
	return r, missing(err)
}
func (p *Postgres) DeleteRoom(ctx context.Context, id int64) error {
	return deleteOne(ctx, p.pool, `DELETE FROM rooms WHERE id=$1`, id)
}

func (p *Postgres) CreateBooking(ctx context.Context, b domain.Booking) (domain.Booking, error) {
	err := p.pool.QueryRow(ctx, `INSERT INTO bookings(room_id,user_id,start_time,end_time,description) VALUES($1,$2,$3,$4,$5) RETURNING id`, b.RoomID, b.UserID, b.StartTime, b.EndTime, b.Description).Scan(&b.ID)
	return b, bookingError(err)
}
func (p *Postgres) GetBooking(ctx context.Context, id int64) (domain.Booking, error) {
	var b domain.Booking
	err := p.pool.QueryRow(ctx, `SELECT id,room_id,user_id,start_time,end_time,description FROM bookings WHERE id=$1`, id).Scan(&b.ID, &b.RoomID, &b.UserID, &b.StartTime, &b.EndTime, &b.Description)
	return b, missing(err)
}
func (p *Postgres) ListBookings(ctx context.Context) ([]domain.Booking, error) {
	rows, err := p.pool.Query(ctx, `SELECT id,room_id,user_id,start_time,end_time,description FROM bookings ORDER BY start_time,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Booking{}
	for rows.Next() {
		var b domain.Booking
		if err := rows.Scan(&b.ID, &b.RoomID, &b.UserID, &b.StartTime, &b.EndTime, &b.Description); err != nil {
			return nil, err
		}
		items = append(items, b)
	}
	return items, rows.Err()
}
func (p *Postgres) UpdateBooking(ctx context.Context, id int64, b domain.Booking) (domain.Booking, error) {
	err := p.pool.QueryRow(ctx, `UPDATE bookings SET room_id=$2,user_id=$3,start_time=$4,end_time=$5,description=$6 WHERE id=$1 RETURNING id`, id, b.RoomID, b.UserID, b.StartTime, b.EndTime, b.Description).Scan(&b.ID)
	return b, bookingError(missing(err))
}
func (p *Postgres) DeleteBooking(ctx context.Context, id int64) error {
	return deleteOne(ctx, p.pool, `DELETE FROM bookings WHERE id=$1`, id)
}

func (p *Postgres) AvailableRooms(ctx context.Context, capacity int, exceptID int64, start, end time.Time) ([]domain.Room, error) {
	rows, err := p.pool.Query(ctx, `SELECT r.id,r.name,r.capacity FROM rooms r WHERE r.capacity >= $1 AND r.id <> $2 AND NOT EXISTS (SELECT 1 FROM bookings b WHERE b.room_id=r.id AND b.start_time < $4 AND b.end_time > $3) ORDER BY r.capacity,r.id`, capacity, exceptID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Room{}
	for rows.Next() {
		var r domain.Room
		if err := rows.Scan(&r.ID, &r.Name, &r.Capacity); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

func deleteOne(ctx context.Context, p *pgxpool.Pool, q string, id int64) error {
	tag, err := p.Exec(ctx, q, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
func bookingError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "bookings_no_overlap" {
		return ErrConflict
	}
	return err
}

const migrationSQL = `
CREATE TABLE IF NOT EXISTS users (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS rooms (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL, capacity INTEGER NOT NULL CHECK (capacity > 0));
CREATE TABLE IF NOT EXISTS bookings (
 id BIGSERIAL PRIMARY KEY, room_id BIGINT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE, start_time TIMESTAMPTZ NOT NULL,
 end_time TIMESTAMPTZ NOT NULL, description TEXT NOT NULL DEFAULT '', CHECK (end_time > start_time));
CREATE INDEX IF NOT EXISTS bookings_room_time_idx ON bookings(room_id, start_time, end_time);
CREATE EXTENSION IF NOT EXISTS btree_gist;
DO $$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'bookings_no_overlap') THEN
  ALTER TABLE bookings ADD CONSTRAINT bookings_no_overlap EXCLUDE USING gist
   (room_id WITH =, tstzrange(start_time, end_time, '[)') WITH &&);
 END IF;
END $$;`
