package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"room-booking/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = domain.ErrNotFound
var ErrConflict = domain.ErrBookingConflict

const (
	// maxConnIdleTime and maxConnLifetime recycle connections so a long running
	// instance does not keep serving connections held by a restarted database.
	maxConnIdleTime = 30 * time.Minute
	maxConnLifetime = time.Hour
)

// Options tunes the connection pool. Zero values fall back to the pgx defaults.
type Options struct {
	MaxConnections int32
	ConnectTimeout time.Duration
	QueryTimeout   time.Duration
}

type Postgres struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

func New(ctx context.Context, url string, opts Options) (*Postgres, error) {
	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if opts.MaxConnections > 0 {
		poolConfig.MaxConns = opts.MaxConnections
	}
	if opts.ConnectTimeout > 0 {
		poolConfig.ConnConfig.ConnectTimeout = opts.ConnectTimeout
	}
	poolConfig.MaxConnIdleTime = maxConnIdleTime
	poolConfig.MaxConnLifetime = maxConnLifetime
	if poolConfig.ConnConfig.RuntimeParams == nil {
		poolConfig.ConnConfig.RuntimeParams = map[string]string{}
	}
	poolConfig.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Postgres{pool: pool, queryTimeout: opts.QueryTimeout}, nil
}

func (p *Postgres) Close() { p.pool.Close() }

// RoomCounts reads both counts from the same database snapshot. EXISTS follows
// the booking interval [start_time, end_time) and counts each room once.
func (p *Postgres) RoomCounts(ctx context.Context) (total, occupied int64, err error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()
	err = p.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE EXISTS (
			SELECT 1 FROM bookings b WHERE b.room_id = r.id
			AND b.start_time <= CURRENT_TIMESTAMP AND b.end_time > CURRENT_TIMESTAMP
		)) FROM rooms r`).Scan(&total, &occupied)
	return total, occupied, err
}

// queryContext bounds every statement so a stuck database cannot hold a request
// open until the client gives up.
func (p *Postgres) queryContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if p.queryTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, p.queryTimeout)
}

func (p *Postgres) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	err := p.pool.QueryRow(ctx, `INSERT INTO users(name) VALUES ($1) RETURNING id`, u.Name).Scan(&u.ID)
	return u, err
}
func (p *Postgres) GetUser(ctx context.Context, id int64) (domain.User, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	var u domain.User
	err := p.pool.QueryRow(ctx, `SELECT id,name FROM users WHERE id=$1`, id).Scan(&u.ID, &u.Name)
	return u, missing(err)
}
func (p *Postgres) ListUsers(ctx context.Context) ([]domain.User, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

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
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	u.Name = strings.TrimSpace(u.Name)
	err := p.pool.QueryRow(ctx, `UPDATE users SET name=$2 WHERE id=$1 RETURNING id`, id, u.Name).Scan(&u.ID)
	return u, missing(err)
}
func (p *Postgres) DeleteUser(ctx context.Context, id int64) error {
	return p.deleteOne(ctx, `DELETE FROM users WHERE id=$1`, id)
}

func (p *Postgres) CreateRoom(ctx context.Context, r domain.Room) (domain.Room, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	err := p.pool.QueryRow(ctx, `INSERT INTO rooms(name,capacity) VALUES($1,$2) RETURNING id`, r.Name, r.Capacity).Scan(&r.ID)
	return r, err
}
func (p *Postgres) GetRoom(ctx context.Context, id int64) (domain.Room, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	var r domain.Room
	err := p.pool.QueryRow(ctx, `SELECT id,name,capacity FROM rooms WHERE id=$1`, id).Scan(&r.ID, &r.Name, &r.Capacity)
	return r, missing(err)
}
func (p *Postgres) ListRooms(ctx context.Context) ([]domain.Room, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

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
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	err := p.pool.QueryRow(ctx, `UPDATE rooms SET name=$2,capacity=$3 WHERE id=$1 RETURNING id`, id, r.Name, r.Capacity).Scan(&r.ID)
	return r, missing(err)
}
func (p *Postgres) DeleteRoom(ctx context.Context, id int64) error {
	return p.deleteOne(ctx, `DELETE FROM rooms WHERE id=$1`, id)
}

func (p *Postgres) CreateBooking(ctx context.Context, b domain.Booking) (domain.Booking, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	err := p.pool.QueryRow(ctx, `INSERT INTO bookings(room_id,user_id,start_time,end_time,description) VALUES($1,$2,$3,$4,$5) RETURNING id`, b.RoomID, b.UserID, b.StartTime, b.EndTime, b.Description).Scan(&b.ID)
	return b, bookingError(err)
}
func (p *Postgres) GetBooking(ctx context.Context, id int64) (domain.Booking, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	var b domain.Booking
	err := p.pool.QueryRow(ctx, `SELECT id,room_id,user_id,start_time,end_time,description FROM bookings WHERE id=$1`, id).Scan(&b.ID, &b.RoomID, &b.UserID, &b.StartTime, &b.EndTime, &b.Description)
	return b, missing(err)
}
func (p *Postgres) ListBookings(ctx context.Context) ([]domain.Booking, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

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
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	err := p.pool.QueryRow(ctx, `UPDATE bookings SET room_id=$2,user_id=$3,start_time=$4,end_time=$5,description=$6 WHERE id=$1 RETURNING id`, id, b.RoomID, b.UserID, b.StartTime, b.EndTime, b.Description).Scan(&b.ID)
	return b, bookingError(missing(err))
}
func (p *Postgres) DeleteBooking(ctx context.Context, id int64) error {
	return p.deleteOne(ctx, `DELETE FROM bookings WHERE id=$1`, id)
}

func (p *Postgres) AvailableRooms(ctx context.Context, capacity int, exceptID int64, start, end time.Time) ([]domain.Room, error) {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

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

func (p *Postgres) deleteOne(ctx context.Context, q string, id int64) error {
	ctx, cancel := p.queryContext(ctx)
	defer cancel()

	tag, err := p.pool.Exec(ctx, q, id)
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
