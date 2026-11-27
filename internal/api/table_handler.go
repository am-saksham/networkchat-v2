package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
)

type TableHandler struct {
	rooms *store.RoomStore
	sync  *SyncNotifier
}

var tableTagPrompts = map[string]string{
	"coding":     "What are you building or debugging right now?",
	"movies":     "What's a movie or series you'd wipe your memory to watch again?",
	"late-night": "What's on your mind tonight that you wouldn't say at noon?",
	"vent":       "Zero-judgment zone — what's been bugging you today?",
	"gaming":     "What game are you grinding lately, and what's your hot take?",
	"music":      "Drop the last song you had on repeat and why it hits.",
	"ai-tech":    "What's the wildest AI tool or idea you've seen this week?",
	"random":     "If you could teleport anywhere for 1 hour right now, where?",
}

type matchTableReq struct {
	Tags []string `json:"tags"`
}

func (h *TableHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	tables, err := h.rooms.ListUserTables(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list tables")
		return
	}

	dtos := make([]roomDTO, 0, len(tables))
	for i := range tables {
		dtos = append(dtos, toRoomDTO(&tables[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": dtos})
}

func (h *TableHandler) Match(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req matchTableReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	cleanTags := make([]string, 0, 2)
	seen := make(map[string]bool)
	for _, raw := range req.Tags {
		t := strings.ToLower(strings.TrimSpace(raw))
		if _, valid := tableTagPrompts[t]; valid && !seen[t] {
			seen[t] = true
			cleanTags = append(cleanTags, t)
			if len(cleanTags) == 2 {
				break
			}
		}
	}
	if len(cleanTags) == 0 {
		writeError(w, http.StatusBadRequest, "pick 1 or 2 valid mood/interest tags")
		return
	}

	icebreaker := tableTagPrompts[cleanTags[0]]
	name := fmt.Sprintf("Table · %s (%s)", strings.Join(cleanTags, " + "), store.NewULID()[18:22])

	table, err := h.rooms.MatchOrCreateTable(
		r.Context(),
		claims.UserID,
		cleanTags,
		name,
		icebreaker,
		8, // 4–8 person micro-room cap
		2*time.Hour,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to match table")
		return
	}

	h.sync.NotifyAll(r.Context(), "rooms_changed")
	writeJSON(w, http.StatusOK, map[string]any{"table": toRoomDTO(table)})
}

func (h *TableHandler) Save(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	roomID := chi.URLParam(r, "id")

	saved, err := h.rooms.SaveTable(r.Context(), roomID, claims.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "active table not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save table")
		return
	}

	h.sync.NotifyAll(r.Context(), "rooms_changed")
	writeJSON(w, http.StatusOK, map[string]any{"room": toRoomDTO(saved)})
}
