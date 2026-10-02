package api

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"room-booking/internal/domain"
	"room-booking/internal/repository"
	"room-booking/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

//go:embed web/index.html
var web embed.FS

type Router struct{ handler http.Handler }

func NewRouter(svc *service.Service, log zerolog.Logger) *Router {
	h := &handler{svc: svc, log: log}
	r := chi.NewRouter()
	r.Use(h.logRequest)
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/", h.index)
	r.Route("/api", func(r chi.Router) {
		r.Route("/users", func(r chi.Router) {
			r.Get("/", h.listUsers)
			r.Post("/", h.createUser)
			r.Route("/{id}", func(r chi.Router) { r.Get("/", h.getUser); r.Put("/", h.updateUser); r.Delete("/", h.deleteUser) })
		})
		r.Route("/rooms", func(r chi.Router) {
			r.Get("/", h.listRooms)
			r.Post("/", h.createRoom)
			r.Route("/{id}", func(r chi.Router) { r.Get("/", h.getRoom); r.Put("/", h.updateRoom); r.Delete("/", h.deleteRoom) })
		})
		r.Route("/bookings", func(r chi.Router) {
			r.Get("/", h.listBookings)
			r.Post("/", h.createBooking)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", h.getBooking)
				r.Put("/", h.updateBooking)
				r.Delete("/", h.deleteBooking)
			})
		})
	})
	return &Router{handler: r}
}

func (r *Router) Handler() http.Handler { return r.handler }

type Server struct{ httpServer *http.Server }

func NewServer(port string, router *Router) *Server {
	return &Server{httpServer: &http.Server{Addr: ":" + port, Handler: router.Handler(), ReadHeaderTimeout: 5 * time.Second}}
}
func (s *Server) ListenAndServe() error              { return s.httpServer.ListenAndServe() }
func (s *Server) Shutdown(ctx context.Context) error { return s.httpServer.Shutdown(ctx) }

type handler struct {
	svc *service.Service
	log zerolog.Logger
}

func (h *handler) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.log.Info().Str("method", r.Method).Str("path", r.URL.Path).Msg("request")
		next.ServeHTTP(w, r)
	})
}
func (h *handler) index(w http.ResponseWriter, _ *http.Request) {
	b, err := web.ReadFile("web/index.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func (h *handler) listUsers(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListUsers(r.Context())
	respond(w, v, err)
}
func (h *handler) createUser(w http.ResponseWriter, r *http.Request) {
	var v domain.User
	if !decode(w, r, &v) {
		return
	}
	result, err := h.svc.CreateUser(r.Context(), v)
	respondCreated(w, result, err)
}
func (h *handler) getUser(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.GetUser(r.Context(), id(r))
	respond(w, v, err)
}
func (h *handler) updateUser(w http.ResponseWriter, r *http.Request) {
	var v domain.User
	if !decode(w, r, &v) {
		return
	}
	result, err := h.svc.UpdateUser(r.Context(), id(r), v)
	respond(w, result, err)
}
func (h *handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	respondEmpty(w, h.svc.DeleteUser(r.Context(), id(r)))
}
func (h *handler) listRooms(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListRooms(r.Context())
	respond(w, v, err)
}
func (h *handler) createRoom(w http.ResponseWriter, r *http.Request) {
	var v domain.Room
	if !decode(w, r, &v) {
		return
	}
	result, err := h.svc.CreateRoom(r.Context(), v)
	respondCreated(w, result, err)
}
func (h *handler) getRoom(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.GetRoom(r.Context(), id(r))
	respond(w, v, err)
}
func (h *handler) updateRoom(w http.ResponseWriter, r *http.Request) {
	var v domain.Room
	if !decode(w, r, &v) {
		return
	}
	result, err := h.svc.UpdateRoom(r.Context(), id(r), v)
	respond(w, result, err)
}
func (h *handler) deleteRoom(w http.ResponseWriter, r *http.Request) {
	respondEmpty(w, h.svc.DeleteRoom(r.Context(), id(r)))
}
func (h *handler) listBookings(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListBookings(r.Context())
	respond(w, v, err)
}
func (h *handler) createBooking(w http.ResponseWriter, r *http.Request) {
	var v service.CreateBookingInput
	if !decode(w, r, &v) {
		return
	}
	b, err := h.svc.CreateBooking(r.Context(), v)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}
func (h *handler) getBooking(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.GetBooking(r.Context(), id(r))
	respond(w, v, err)
}
func (h *handler) updateBooking(w http.ResponseWriter, r *http.Request) {
	var v domain.Booking
	if !decode(w, r, &v) {
		return
	}
	b, err := h.svc.UpdateBooking(r.Context(), id(r), v)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}
func (h *handler) deleteBooking(w http.ResponseWriter, r *http.Request) {
	respondEmpty(w, h.svc.DeleteBooking(r.Context(), id(r)))
}

func id(r *http.Request) int64 { n, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64); return n }
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return false
	}
	return true
}
func respond[T any](w http.ResponseWriter, v T, err error) {
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
func respondCreated[T any](w http.ResponseWriter, v T, err error) {
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}
func respondEmpty(w http.ResponseWriter, err error) {
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func writeServiceError(w http.ResponseWriter, err error) {
	var unavailable *service.UnavailableError
	switch {
	case errors.As(err, &unavailable):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "suggestion": unavailable.Suggestion})
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, repository.ErrConflict):
		writeError(w, http.StatusConflict, err)
	default:
		writeError(w, http.StatusBadRequest, err)
	}
}
func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
