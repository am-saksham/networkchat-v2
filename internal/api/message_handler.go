package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/lounge"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
)

type MessageHandler struct {
	messages *store.MessageStore
	rooms    *store.RoomStore
	lounges  *lounge.Store
}

func (h *MessageHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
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
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify room")
		return
	}

	if room.IsPrivate() || room.IsDM {
		member, err := h.rooms.IsMember(r.Context(), roomID, claims.UserID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		if !member {
			writeError(w, http.StatusForbidden, "join private room before reading messages")
			return
		}
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	// Vibe Lounges read directly from Valkey 50-message 24h ring-buffer.
	if lounge.IsLoungeRoom(roomID) && h.lounges != nil {
		msgs, err := h.lounges.GetMessages(r.Context(), roomID, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to fetch lounge messages")
			return
		}
		if msgs == nil {
			msgs = []store.Message{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"messages":  msgs,
			"has_more":  false,
			"slow_mode": h.lounges.IsSlowMode(r.Context(), roomID),
		})
		return
	}

	before := time.Now().UTC().Add(time.Second)
	if b := r.URL.Query().Get("before"); b != "" {
		parsed, err := time.Parse(time.RFC3339Nano, b)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid before cursor (expected RFC3339)")
			return
		}
		before = parsed
	}

	// Fetch limit+1 to determine has_more without a separate COUNT query.
	msgs, err := h.messages.GetHistory(r.Context(), roomID, before, limit+1)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch messages")
		return
	}

	hasMore := false
	if len(msgs) > limit {
		hasMore = true
		msgs = msgs[:limit]
	}

	if msgs == nil {
		msgs = []store.Message{}
	}

	resp := map[string]any{
		"messages": msgs,
		"has_more": hasMore,
	}
	if hasMore && len(msgs) > 0 {
		resp["next_cursor"] = msgs[len(msgs)-1].CreatedAt.Format(time.RFC3339Nano)
	}
	writeJSON(w, http.StatusOK, resp)
}

type ackReq struct {
	MessageIDs []string `json:"message_ids"`
}

func (h *MessageHandler) AckDeliveries(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	roomID := chi.URLParam(r, "id")

	var req ackReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	purged, err := h.messages.AckDeliveries(r.Context(), roomID, claims.UserID, req.MessageIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to acknowledge messages")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"acked":  len(req.MessageIDs),
		"purged": purged,
	})
}
