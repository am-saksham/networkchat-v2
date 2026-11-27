package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/store"
)

type DMHandler struct {
	rooms *store.RoomStore
	users *store.UserStore
	sync  *SyncNotifier
}

func (h *DMHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	dms, err := h.rooms.ListDMsForUser(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list direct messages")
		return
	}
	if dms == nil {
		dms = []store.DMThread{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dms": dms})
}

type openDMReq struct {
	UserID string `json:"user_id"`
}

func (h *DMHandler) Open(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req openDMReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	peerID := strings.TrimSpace(req.UserID)
	if peerID == "" || peerID == claims.UserID {
		writeError(w, http.StatusBadRequest, "valid peer user_id is required")
		return
	}

	if _, err := h.users.GetByID(r.Context(), peerID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "operator not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify operator")
		return
	}

	thread, err := h.rooms.GetOrCreateDM(r.Context(), claims.UserID, peerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to open direct message")
		return
	}
	h.sync.NotifyUser(r.Context(), peerID, "dms_changed")
	writeJSON(w, http.StatusOK, thread)
}
