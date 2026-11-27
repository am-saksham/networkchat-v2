package gateway

import (
	"encoding/json"
	"net/http"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/metrics"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/coder/websocket"
	"github.com/rs/zerolog/log"
)

// NewHandler returns the HTTP handler for WebSocket upgrades and health checks.
func NewHandler(hub *Hub, jwtMgr *auth.JWTManager) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.Handle("/metrics", metrics.Handler())

	mux.HandleFunc("/ws/connect", func(w http.ResponseWriter, r *http.Request) {
		var preAuthedClaims *auth.Claims
		if token := r.URL.Query().Get("token"); token != "" {
			claims, err := jwtMgr.ValidateAccessToken(token)
			if err != nil {
				http.Error(w, "invalid token", http.StatusUnauthorized)
				return
			}
			preAuthedClaims = claims
		}

		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			InsecureSkipVerify: true,
		})
		if err != nil {
			log.Warn().Err(err).Msg("websocket accept failed")
			return
		}

		conn := newConn(r.Context(), ws, hub)
		if preAuthedClaims != nil {
			conn.userID = preAuthedClaims.UserID
			conn.username = preAuthedClaims.Username
			conn.sessionID = store.NewULID()
			conn.authed = true
			hub.refreshPresence(conn)
		}

		log.Info().
			Str("remote", r.RemoteAddr).
			Bool("pre_authed", conn.authed).
			Msg("client connected")

		metrics.WSConnections.Inc()
		defer metrics.WSConnections.Dec()

		go conn.writePump()
		conn.readPump()
	})

	return mux
}
