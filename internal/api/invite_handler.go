package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
)

type InviteHandler struct {
	invites *store.InviteStore
	rooms   *store.RoomStore
	users   *store.UserStore
	sync    *SyncNotifier
}

type inviteReq struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
}

func (h *InviteHandler) Invite(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	roomID := chi.URLParam(r, "id")

	if roomID == "global" {
		writeError(w, http.StatusBadRequest, "cannot invite users to the Global channel")
		return
	}

	room, err := h.rooms.GetByID(r.Context(), roomID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "room not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify room")
		return
	}

	// Private (password-protected) rooms can only be invited to by their creator.
	if room.IsPrivate() && (room.AdminID == nil || *room.AdminID != claims.UserID) {
		writeError(w, http.StatusForbidden, "only the room creator can invite users to a private room")
		return
	}

	var req inviteReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	inviteeID := strings.TrimSpace(req.UserID)
	if inviteeID == "" && strings.TrimSpace(req.Username) != "" {
		u, err := h.users.GetByUsername(r.Context(), strings.TrimSpace(req.Username))
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "invitee user not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to lookup invitee")
			return
		}
		inviteeID = u.ID
	}
	if inviteeID == "" {
		writeError(w, http.StatusBadRequest, "user_id or username is required")
		return
	}
	if inviteeID == claims.UserID {
		writeError(w, http.StatusBadRequest, "cannot invite yourself")
		return
	}

	inv, err := h.invites.Create(r.Context(), roomID, claims.UserID, inviteeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create invite")
		return
	}
	h.sync.NotifyUser(r.Context(), inviteeID, "invites_changed")
	writeJSON(w, http.StatusCreated, inv)
}

func (h *InviteHandler) ListPending(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	invites, err := h.invites.ListPending(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list invites")
		return
	}
	if invites == nil {
		invites = []store.Invite{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

func (h *InviteHandler) Accept(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	inviteID := chi.URLParam(r, "id")

	roomID, err := h.invites.Accept(r.Context(), inviteID, claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "pending invite not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to accept invite")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"accepted": true,
		"room_id":  roomID,
	})
}

func (h *InviteHandler) Decline(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	inviteID := chi.URLParam(r, "id")

	err := h.invites.Decline(r.Context(), inviteID, claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "pending invite not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decline invite")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"declined": true})
}
