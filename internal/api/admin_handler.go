package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/presence"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
)

type AdminHandler struct {
	users    *store.UserStore
	rooms    *store.RoomStore
	admin    *store.AdminStore
	presence *presence.Tracker
}

func (h *AdminHandler) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		u, err := h.users.GetByID(r.Context(), claims.UserID)
		if err != nil || u.Role != "admin" {
			writeError(w, http.StatusForbidden, "admin privileges required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *AdminHandler) Overview(w http.ResponseWriter, r *http.Request) {
	stats, err := h.admin.GetStats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load stats")
		return
	}
	onlineCount := 0
	if h.presence != nil {
		if online, err := h.presence.GetOnlineUsers(r.Context()); err == nil {
			onlineCount = len(online)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":        stats,
		"online_users": onlineCount,
	})
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.users.ListAll(r.Context(), 200, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	out := make([]map[string]any, 0, len(users))
	for _, u := range users {
		out = append(out, map[string]any{
			"user_id":      u.ID,
			"username":     u.Username,
			"display_name": u.DisplayName,
			"role":         u.Role,
			"has_avatar":   u.AvatarURL != "",
			"created_at":   u.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

type setRoleReq struct {
	Role string `json:"role"`
}

func (h *AdminHandler) SetUserRole(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	targetID := chi.URLParam(r, "id")
	if targetID == claims.UserID {
		writeError(w, http.StatusBadRequest, "cannot change your own role")
		return
	}

	var req setRoleReq
	if err := decodeJSON(r, &req); err != nil || (req.Role != "admin" && req.Role != "user") {
		writeError(w, http.StatusBadRequest, "role must be 'admin' or 'user'")
		return
	}

	if err := h.users.SetRole(r.Context(), targetID, req.Role); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update role")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true, "role": req.Role})
}

func (h *AdminHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	targetID := chi.URLParam(r, "id")
	if targetID == claims.UserID {
		writeError(w, http.StatusBadRequest, "cannot delete your own account from admin panel")
		return
	}

	if err := h.users.Delete(r.Context(), targetID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *AdminHandler) ListRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := h.admin.ListRooms(r.Context(), 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rooms")
		return
	}
	if rooms == nil {
		rooms = []store.AdminRoomRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": rooms})
}

func (h *AdminHandler) DeleteRoom(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "id")
	if roomID == "global" {
		writeError(w, http.StatusBadRequest, "cannot delete the Global channel")
		return
	}
	if err := h.rooms.Delete(r.Context(), roomID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "room not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete room")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *AdminHandler) SweepRooms(w http.ResponseWriter, r *http.Request) {
	archived, deleted, err := h.rooms.ArchiveInactive(r.Context(), 90*24*time.Hour, 24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to run room lifecycle sweep")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"archived":      archived,
		"deleted_empty": deleted,
	})
}

func (h *AdminHandler) ListMessages(w http.ResponseWriter, r *http.Request) {
	msgs, err := h.admin.ListRecentMessages(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list messages")
		return
	}
	if msgs == nil {
		msgs = []store.AdminMessageRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (h *AdminHandler) DeleteMessage(w http.ResponseWriter, r *http.Request) {
	msgID := chi.URLParam(r, "id")
	if err := h.admin.DeleteMessage(r.Context(), msgID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "message not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete message")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
