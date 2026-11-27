package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/ratelimit"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	maxRoomsPerUser       = 20
	roomCreateRateLimit   = 5
	roomCreateRateWindow  = time.Hour
)

type RoomHandler struct {
	rooms   *store.RoomStore
	limiter *ratelimit.Limiter
}

type roomDTO struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	AdminID    *string  `json:"admin_id,omitempty"`
	IsPrivate  bool     `json:"is_private"`
	IsMember   bool     `json:"is_member"`
	IsTable    bool     `json:"is_table,omitempty"`
	TableTags  []string `json:"table_tags,omitempty"`
	Icebreaker string   `json:"icebreaker,omitempty"`
	ExpiresAt  any      `json:"expires_at,omitempty"`
	MaxMembers int      `json:"max_members"`
	CreatedAt  any      `json:"created_at"`
}

func toRoomDTO(r *store.Room) roomDTO {
	return roomDTO{
		ID:         r.ID,
		Name:       r.Name,
		AdminID:    r.AdminID,
		IsPrivate:  r.IsPrivate(),
		IsMember:   r.IsMember,
		IsTable:    r.IsTable,
		TableTags:  r.TableTags,
		Icebreaker: r.Icebreaker,
		ExpiresAt:  r.ExpiresAt,
		MaxMembers: r.MaxMembers,
		CreatedAt:  r.CreatedAt,
	}
}

func (h *RoomHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	rooms, err := h.rooms.ListForUser(r.Context(), claims.UserID, query, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rooms")
		return
	}

	dtos := make([]roomDTO, 0, len(rooms))
	for i := range rooms {
		dtos = append(dtos, toRoomDTO(&rooms[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": dtos})
}

type createRoomReq struct {
	Name       string `json:"name"`
	Password   string `json:"password"`
	MaxMembers int    `json:"max_members"`
}

func (h *RoomHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req createRoomReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if len(req.Name) < 2 {
		writeError(w, http.StatusBadRequest, "room name must be >= 2 chars")
		return
	}

	if h.limiter != nil {
		allowed, err := h.limiter.Allow(r.Context(), claims.UserID, "create_room", roomCreateRateLimit, roomCreateRateWindow)
		if err == nil && !allowed {
			writeError(w, http.StatusTooManyRequests, "room creation rate limit exceeded (max 5/hour)")
			return
		}
	}

	owned, err := h.rooms.CountOwnedActive(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify room quota")
		return
	}
	if owned >= maxRoomsPerUser {
		writeError(w, http.StatusTooManyRequests, "active room limit reached (max 20 rooms per user)")
		return
	}

	room, err := h.rooms.Create(r.Context(), req.Name, claims.UserID, req.Password, req.MaxMembers)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "room name already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create room")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"room_id":     room.ID,
		"name":        room.Name,
		"admin_id":    room.AdminID,
		"is_private":  room.IsPrivate(),
		"max_members": room.MaxMembers,
		"created_at":  room.CreatedAt,
	})
}

func (h *RoomHandler) Get(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "id")
	room, err := h.rooms.GetByID(r.Context(), roomID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "room not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get room")
		return
	}

	members, err := h.rooms.ListMembers(r.Context(), roomID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list members")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"room":    toRoomDTO(room),
		"members": members,
	})
}

type joinRoomReq struct {
	Password string `json:"password"`
}

func (h *RoomHandler) Join(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	roomID := chi.URLParam(r, "id")

	room, err := h.rooms.GetByID(r.Context(), roomID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "room not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get room")
		return
	}

	var req joinRoomReq
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}

	if !room.CheckPassword(req.Password) {
		writeError(w, http.StatusForbidden, "wrong room password")
		return
	}

	if err := h.rooms.AddMember(r.Context(), roomID, claims.UserID, "member"); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to join room")
		return
	}
	_ = h.rooms.TouchActivity(r.Context(), roomID, time.Now().UTC())

	writeJSON(w, http.StatusOK, map[string]any{
		"joined":  true,
		"room_id": roomID,
	})
}

func (h *RoomHandler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	roomID := chi.URLParam(r, "id")

	room, err := h.rooms.GetByID(r.Context(), roomID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "room not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get room")
		return
	}

	if room.AdminID == nil || *room.AdminID != claims.UserID {
		writeError(w, http.StatusForbidden, "only the room admin can delete this room")
		return
	}

	if err := h.rooms.Delete(r.Context(), roomID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete room")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
