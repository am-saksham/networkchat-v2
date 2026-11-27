package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/presence"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type UserHandler struct {
	users    *store.UserStore
	presence *presence.Tracker
	sync     *SyncNotifier
}

func (h *UserHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	user, err := h.users.GetByID(r.Context(), claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch user")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":      user.ID,
		"username":     user.Username,
		"display_name": user.DisplayName,
		"avatar_url":   user.AvatarURL,
		"role":         user.Role,
		"created_at":   user.CreatedAt,
	})
}

type updateMeReq struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
}

func (h *UserHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req updateMeReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username != "" && (len(req.Username) < 3 || len(req.Username) > 32) {
		writeError(w, http.StatusBadRequest, "username must be 3..32 characters")
		return
	}
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if len(req.DisplayName) < 1 || len(req.DisplayName) > 64 {
		writeError(w, http.StatusBadRequest, "display_name must be 1..64 characters")
		return
	}
	if len(req.AvatarURL) > 350*1024 {
		writeError(w, http.StatusBadRequest, "avatar image too large (max ~250 KB)")
		return
	}
	if req.AvatarURL != "" &&
		!strings.HasPrefix(req.AvatarURL, "data:image/") &&
		!strings.HasPrefix(req.AvatarURL, "https://") {
		writeError(w, http.StatusBadRequest, "invalid avatar_url format")
		return
	}

	user, err := h.users.UpdateProfile(r.Context(), claims.UserID, req.Username, req.DisplayName, req.AvatarURL)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "username already taken")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update profile")
		return
	}

	h.sync.NotifyAll(r.Context(), "profile_changed")
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":      user.ID,
		"username":     user.Username,
		"display_name": user.DisplayName,
		"avatar_url":   user.AvatarURL,
		"role":         user.Role,
		"created_at":   user.CreatedAt,
	})
}

func (h *UserHandler) GetOnline(w http.ResponseWriter, r *http.Request) {
	users, err := h.presence.GetOnlineUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch online users")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users": users,
	})
}

func (h *UserHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")
	user, err := h.users.GetByID(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch user")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":      user.ID,
		"username":     user.Username,
		"display_name": user.DisplayName,
		"avatar_url":   user.AvatarURL,
		"role":         user.Role,
		"created_at":   user.CreatedAt,
	})
}
