package api

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"room-booking/internal/config"
	"room-booking/internal/service"
	"room-booking/internal/telemetry"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"
)

const maxRequestBodySize = 1 << 20

//go:embed web/index.html
var web embed.FS

type Router struct {
	handler http.Handler
}

type Application interface {
	CreateUser(context.Context, service.User) (service.User, error)
	GetUser(context.Context, int64) (service.User, error)
	ListUsers(context.Context) ([]service.User, error)
	UpdateUser(context.Context, int64, service.User) (service.User, error)
	DeleteUser(context.Context, int64) error
	CreateRoom(context.Context, service.Room) (service.Room, error)
	GetRoom(context.Context, int64) (service.Room, error)
	ListRooms(context.Context) ([]service.Room, error)
	UpdateRoom(context.Context, int64, service.Room) (service.Room, error)
	DeleteRoom(context.Context, int64) error
	CreateBooking(context.Context, service.CreateBookingInput) (service.Booking, error)
	GetBooking(context.Context, int64) (service.Booking, error)
	ListBookings(context.Context) ([]service.Booking, error)
	UpdateBooking(context.Context, int64, service.Booking) (service.Booking, error)
	DeleteBooking(context.Context, int64) error
}

func NewRouter(application Application, log zerolog.Logger, metrics *telemetry.Metrics) *Router {
	handler := &handler{application: application, log: log}
	router := chi.NewRouter()
	router.Use(middleware.SetHeader("X-App-Version", config.AppVersion()))
	router.Use(handler.logRequest)
	router.Use(handler.observeRequests(metrics))
	router.Use(handler.recoverRequest)
	router.Get("/metrics", metrics.ServeHTTP)
	router.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/", handler.index)
	router.Route("/api", func(router chi.Router) {
		router.Route("/users", func(router chi.Router) {
			router.Get("/", handler.listUsers)
			router.Post("/", handler.createUser)
			router.Route("/{id}", func(router chi.Router) {
				router.Get("/", handler.getUser)
				router.Put("/", handler.updateUser)
				router.Delete("/", handler.deleteUser)
			})
		})
		router.Route("/rooms", func(router chi.Router) {
			router.Get("/", handler.listRooms)
			router.Post("/", handler.createRoom)
			router.Route("/{id}", func(router chi.Router) {
				router.Get("/", handler.getRoom)
				router.Put("/", handler.updateRoom)
				router.Delete("/", handler.deleteRoom)
			})
		})
		router.Route("/bookings", func(router chi.Router) {
			router.Get("/", handler.listBookings)
			router.Post("/", handler.createBooking)
			router.Route("/{id}", func(router chi.Router) {
				router.Get("/", handler.getBooking)
				router.Put("/", handler.updateBooking)
				router.Delete("/", handler.deleteBooking)
			})
		})
	})

	return &Router{handler: router}
}

func (r *Router) Handler() http.Handler {
	return r.handler
}

type Server struct {
	httpServer *http.Server
}

func NewServer(port string, router *Router) *Server {
	return &Server{httpServer: &http.Server{
		Addr:              ":" + port,
		Handler:           router.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}}
}

func (s *Server) ListenAndServe() error {
	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

type handler struct {
	application Application
	log         zerolog.Logger
}

func (h *handler) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		response := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(response, r)
		if r.URL.Path == "/health" || r.URL.Path == "/metrics" {
			return
		}
		event := h.log.Info()
		if response.Status() >= http.StatusInternalServerError {
			event = h.log.Error()
		} else if response.Status() >= http.StatusBadRequest {
			event = h.log.Warn()
		}
		event.Str("method", r.Method).Str("path", r.URL.Path).
			Int("status", response.Status()).Int64("duration_ms", time.Since(start).Milliseconds()).Msg("request completed")
	})
}

func (h *handler) index(w http.ResponseWriter, _ *http.Request) {
	page, err := web.ReadFile("web/index.html")
	if err != nil {
		h.log.Error().Err(err).Msg("read index page")
		writeError(w, http.StatusInternalServerError, errors.New("internal server error"))
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := w.Write(page); err != nil {
		h.log.Error().Err(err).Msg("write index response")
	}
}

func (h *handler) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.application.ListUsers(r.Context())
	respond(h.log, w, usersResponse(users), err)
}

func (h *handler) createUser(w http.ResponseWriter, r *http.Request) {
	var request userRequest
	if !decode(w, r, &request) {
		return
	}

	user, err := h.application.CreateUser(r.Context(), service.User{Name: request.Name})
	respondCreated(h.log, w, userResponseFromService(user), err)
}

func (h *handler) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	user, err := h.application.GetUser(r.Context(), id)
	respond(h.log, w, userResponseFromService(user), err)
}

func (h *handler) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var request userRequest
	if !decode(w, r, &request) {
		return
	}

	user, err := h.application.UpdateUser(r.Context(), id, service.User{Name: request.Name})
	respond(h.log, w, userResponseFromService(user), err)
}

func (h *handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	respondEmpty(h.log, w, h.application.DeleteUser(r.Context(), id))
}

func (h *handler) listRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := h.application.ListRooms(r.Context())
	respond(h.log, w, roomsResponse(rooms), err)
}

func (h *handler) createRoom(w http.ResponseWriter, r *http.Request) {
	var request roomRequest
	if !decode(w, r, &request) {
		return
	}

	room, err := h.application.CreateRoom(r.Context(), service.Room{Name: request.Name, Capacity: request.Capacity})
	respondCreated(h.log, w, roomResponseFromService(room), err)
}

func (h *handler) getRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	room, err := h.application.GetRoom(r.Context(), id)
	respond(h.log, w, roomResponseFromService(room), err)
}

func (h *handler) updateRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var request roomRequest
	if !decode(w, r, &request) {
		return
	}

	room, err := h.application.UpdateRoom(r.Context(), id, service.Room{Name: request.Name, Capacity: request.Capacity})
	respond(h.log, w, roomResponseFromService(room), err)
}

func (h *handler) deleteRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	respondEmpty(h.log, w, h.application.DeleteRoom(r.Context(), id))
}

func (h *handler) listBookings(w http.ResponseWriter, r *http.Request) {
	bookings, err := h.application.ListBookings(r.Context())
	respond(h.log, w, bookingsResponse(bookings), err)
}

func (h *handler) createBooking(w http.ResponseWriter, r *http.Request) {
	var request bookingRequest
	if !decode(w, r, &request) {
		return
	}

	booking, err := h.application.CreateBooking(r.Context(), request.toService())
	h.logBookingResult("created", booking, err)
	respondCreated(h.log, w, bookingResponseFromService(booking), err)
}

func (h *handler) getBooking(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	booking, err := h.application.GetBooking(r.Context(), id)
	respond(h.log, w, bookingResponseFromService(booking), err)
}

func (h *handler) updateBooking(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var request bookingRequest
	if !decode(w, r, &request) {
		return
	}

	booking, err := h.application.UpdateBooking(r.Context(), id, request.toServiceBooking())
	h.logBookingResult("updated", booking, err)
	respond(h.log, w, bookingResponseFromService(booking), err)
}

func (h *handler) deleteBooking(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := h.application.DeleteBooking(r.Context(), id)
	if err == nil {
		h.log.Info().Int64("booking_id", id).Msg("booking deleted")
	}
	respondEmpty(h.log, w, err)
}

func (h *handler) logBookingResult(action string, booking service.Booking, err error) {
	if err == nil {
		h.log.Info().Int64("booking_id", booking.ID).Int64("room_id", booking.RoomID).
			Int64("user_id", booking.UserID).Msg("booking " + action)
		return
	}
	var unavailable *service.UnavailableError
	if errors.As(err, &unavailable) {
		event := h.log.Warn().Int64("room_id", booking.RoomID).Int64("user_id", booking.UserID)
		if unavailable.Suggestion != nil {
			event = event.Int64("suggested_room_id", unavailable.Suggestion.RoomID)
		}
		event.Msg("booking unavailable")
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, errors.New("invalid resource id"))
		return 0, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodySize)
	defer func() {
		_ = r.Body.Close()
	}()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, errors.New("request body must contain one JSON value"))
		return false
	}
	return true
}

func respond[T any](log zerolog.Logger, w http.ResponseWriter, value T, err error) {
	if err != nil {
		writeServiceError(log, w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func respondCreated[T any](log zerolog.Logger, w http.ResponseWriter, value T, err error) {
	if err != nil {
		writeServiceError(log, w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

func respondEmpty(log zerolog.Logger, w http.ResponseWriter, err error) {
	if err != nil {
		writeServiceError(log, w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeServiceError maps the errors the application layer reports to status
// codes. Anything it does not recognise is internal: the cause is logged and
// the client gets a generic message, so database details never leak out.
func writeServiceError(log zerolog.Logger, w http.ResponseWriter, err error) {
	var unavailable *service.UnavailableError
	var validation *service.ValidationError
	switch {
	case errors.As(err, &unavailable):
		writeJSON(w, http.StatusConflict, errorResponse{
			Error:      err.Error(),
			Suggestion: suggestionResponseFromService(unavailable.Suggestion),
		})
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.As(err, &validation):
		writeError(w, http.StatusBadRequest, err)
	default:
		log.Error().Err(err).Msg("request failed")
		writeError(w, http.StatusInternalServerError, errors.New("internal server error"))
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, errorResponse{Error: err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		// The response may already have been committed, so it cannot be reported to the client.
		return
	}
}

type userRequest struct {
	Name string `json:"name"`
}

type roomRequest struct {
	Name     string `json:"name"`
	Capacity int    `json:"capacity"`
}

type bookingRequest struct {
	RoomID      *int64    `json:"room_id"`
	UserID      int64     `json:"user_id"`
	Capacity    *int      `json:"capacity"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Description string    `json:"description"`
}

func (r bookingRequest) toService() service.CreateBookingInput {
	return service.CreateBookingInput{
		RoomID:      r.RoomID,
		UserID:      r.UserID,
		Capacity:    r.Capacity,
		StartTime:   r.StartTime,
		EndTime:     r.EndTime,
		Description: r.Description,
	}
}

func (r bookingRequest) toServiceBooking() service.Booking {
	return service.Booking{
		RoomID:      dereference(r.RoomID),
		UserID:      r.UserID,
		StartTime:   r.StartTime,
		EndTime:     r.EndTime,
		Description: r.Description,
	}
}

func dereference(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

type userResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type roomResponse struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Capacity int    `json:"capacity"`
}

type bookingResponse struct {
	ID          int64     `json:"id"`
	RoomID      int64     `json:"room_id"`
	UserID      int64     `json:"user_id"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Description string    `json:"description"`
}

type suggestionResponse struct {
	RoomID int64     `json:"room_id"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
}

type errorResponse struct {
	Error      string              `json:"error"`
	Suggestion *suggestionResponse `json:"suggestion,omitempty"`
}

func userResponseFromService(user service.User) userResponse {
	return userResponse{ID: user.ID, Name: user.Name}
}

func usersResponse(users []service.User) []userResponse {
	result := make([]userResponse, len(users))
	for index, user := range users {
		result[index] = userResponseFromService(user)
	}
	return result
}

func roomResponseFromService(room service.Room) roomResponse {
	return roomResponse{ID: room.ID, Name: room.Name, Capacity: room.Capacity}
}

func roomsResponse(rooms []service.Room) []roomResponse {
	result := make([]roomResponse, len(rooms))
	for index, room := range rooms {
		result[index] = roomResponseFromService(room)
	}
	return result
}

func bookingResponseFromService(booking service.Booking) bookingResponse {
	return bookingResponse{
		ID:          booking.ID,
		RoomID:      booking.RoomID,
		UserID:      booking.UserID,
		StartTime:   booking.StartTime,
		EndTime:     booking.EndTime,
		Description: booking.Description,
	}
}

func bookingsResponse(bookings []service.Booking) []bookingResponse {
	result := make([]bookingResponse, len(bookings))
	for index, booking := range bookings {
		result[index] = bookingResponseFromService(booking)
	}
	return result
}

func suggestionResponseFromService(suggestion *service.Suggestion) *suggestionResponse {
	if suggestion == nil {
		return nil
	}
	return &suggestionResponse{RoomID: suggestion.RoomID, Start: suggestion.Start, End: suggestion.End}
}
