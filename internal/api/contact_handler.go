package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
)

type ContactHandler struct {
	contacts *store.ContactStore
	users    *store.UserStore
	sync     *SyncNotifier
}

func (h *ContactHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	items, err := h.contacts.ListForUser(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list contacts")
		return
	}
	if items == nil {
		items = []store.Contact{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"contacts": items})
}

type contactRequestBody struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
}

func (h *ContactHandler) SendRequest(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req contactRequestBody
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	targetID := strings.TrimSpace(req.UserID)
	if targetID == "" && strings.TrimSpace(req.Username) != "" {
		u, err := h.users.GetByUsername(r.Context(), strings.TrimSpace(req.Username))
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "operator not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to look up operator")
			return
		}
		targetID = u.ID
	}
	if targetID == "" {
		writeError(w, http.StatusBadRequest, "user_id or username is required")
		return
	}
	if targetID == claims.UserID {
		writeError(w, http.StatusBadRequest, "cannot add yourself as a contact")
		return
	}

	c, err := h.contacts.SendRequest(r.Context(), claims.UserID, targetID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to send friend request")
		return
	}
	h.sync.NotifyUser(r.Context(), targetID, "contacts_changed")
	writeJSON(w, http.StatusCreated, c)
}

func (h *ContactHandler) Accept(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	peerID, err := h.contacts.Accept(r.Context(), id, claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "pending request not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to accept request")
		return
	}
	h.sync.NotifyUser(r.Context(), peerID, "contacts_changed")
	writeJSON(w, http.StatusOK, map[string]any{"accepted": true})
}

func (h *ContactHandler) Decline(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	peerID, err := h.contacts.Decline(r.Context(), id, claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "pending request not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decline request")
		return
	}
	h.sync.NotifyUser(r.Context(), peerID, "contacts_changed")
	writeJSON(w, http.StatusOK, map[string]any{"declined": true})
}

func (h *ContactHandler) Remove(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	peerID, err := h.contacts.Remove(r.Context(), id, claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "contact not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove contact")
		return
	}
	h.sync.NotifyUser(r.Context(), peerID, "contacts_changed")
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}
