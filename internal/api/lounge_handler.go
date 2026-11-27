package api

import (
	"net/http"
	"strings"

	"github.com/am-saksham/networkchat-v2/internal/lounge"
	"github.com/am-saksham/networkchat-v2/internal/presence"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
)

type LoungeHandler struct {
	rooms    *store.RoomStore
	presence *presence.Tracker
	lounges  *lounge.Store
}

type loungeDTO struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	RoomID      string `json:"room_id"`
	OnlineCount int    `json:"online_count"`
	Capacity    int    `json:"capacity"`
	SlowMode    bool   `json:"slow_mode"`
}

func (h *LoungeHandler) List(w http.ResponseWriter, r *http.Request) {
	onlineUsers, _ := h.presence.GetOnlineUsers(r.Context())

	// Count online users per room ID.
	counts := make(map[string]int)
	for _, u := range onlineUsers {
		for _, rid := range u.RoomIDs {
			counts[rid]++
		}
	}

	dtos := make([]loungeDTO, 0, len(lounge.DefaultTopics))
	for _, t := range lounge.DefaultTopics {
		primaryID := lounge.RoomIDForTopic(t.Slug)
		totalOnline := 0
		for rid, c := range counts {
			if rid == primaryID || strings.HasPrefix(rid, primaryID+":") {
				totalOnline += c
			}
		}
		dtos = append(dtos, loungeDTO{
			Slug:        t.Slug,
			Name:        t.Name,
			Description: t.Description,
			RoomID:      primaryID,
			OnlineCount: totalOnline,
			Capacity:    lounge.ShardCapacity,
			SlowMode:    h.lounges.IsSlowMode(r.Context(), primaryID),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"lounges": dtos})
}

// Join assigns the user to the lowest non-full shard (<200 active users) for the topic,
// auto-creating an overflow shard in PostgreSQL if all existing shards are full.
func (h *LoungeHandler) Join(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "topic")
	var valid bool
	for _, t := range lounge.DefaultTopics {
		if t.Slug == slug {
			valid = true
			break
		}
	}
	if !valid {
		writeError(w, http.StatusNotFound, "lounge topic not found")
		return
	}

	onlineUsers, _ := h.presence.GetOnlineUsers(r.Context())
	counts := make(map[string]int)
	for _, u := range onlineUsers {
		for _, rid := range u.RoomIDs {
			counts[rid]++
		}
	}

	room, err := h.rooms.GetOrCreateAvailableLoungeShard(r.Context(), slug, counts, lounge.ShardCapacity)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to assign lounge shard")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"room":      toRoomDTO(room),
		"slow_mode": h.lounges.IsSlowMode(r.Context(), room.ID),
	})
}
