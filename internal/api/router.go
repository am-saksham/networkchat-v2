package api

import (
	"net/http"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/lounge"
	"github.com/am-saksham/networkchat-v2/internal/metrics"
	"github.com/am-saksham/networkchat-v2/internal/presence"
	"github.com/am-saksham/networkchat-v2/internal/ratelimit"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func NewRouter(db *store.Store, jwtMgr *auth.JWTManager, tracker *presence.Tracker, limiter *ratelimit.Limiter, lounges *lounge.Store, sync *SyncNotifier) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(requestLogger)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:5173", "https://localhost"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Handle("/metrics", metrics.Handler())

	authH := &AuthHandler{users: db.Users, jwtMgr: jwtMgr}
	userH := &UserHandler{users: db.Users, presence: tracker, sync: sync}
	roomH := &RoomHandler{rooms: db.Rooms, limiter: limiter}
	msgH := &MessageHandler{messages: db.Messages, rooms: db.Rooms, lounges: lounges}
	loungeH := &LoungeHandler{rooms: db.Rooms, presence: tracker, lounges: lounges}
	invH := &InviteHandler{invites: db.Invites, rooms: db.Rooms, users: db.Users, sync: sync}
	contactH := &ContactHandler{contacts: db.Contacts, users: db.Users, sync: sync}
	dmH := &DMHandler{rooms: db.Rooms, users: db.Users, sync: sync}
	tableH := &TableHandler{rooms: db.Rooms, sync: sync}
	adminH := &AdminHandler{users: db.Users, rooms: db.Rooms, admin: db.Admin, presence: tracker}

	r.Route("/api/v1", func(r chi.Router) {
		// Public auth endpoints
		r.Post("/auth/register", authH.Register)
		r.Post("/auth/login", authH.Login)
		r.Post("/auth/refresh", authH.Refresh)

		// Protected endpoints
		r.Group(func(r chi.Router) {
			r.Use(auth.Middleware(jwtMgr))

			r.Get("/users/me", userH.GetMe)
			r.Patch("/users/me", userH.UpdateMe)
			r.Get("/users/online", userH.GetOnline)
			r.Get("/users/{id}", userH.GetByID)

			r.Get("/rooms", roomH.List)
			r.Post("/rooms", roomH.Create)
			r.Get("/rooms/{id}", roomH.Get)
			r.Post("/rooms/{id}/join", roomH.Join)
			r.Delete("/rooms/{id}", roomH.Delete)
			r.Get("/rooms/{id}/messages", msgH.GetHistory)
			r.Post("/rooms/{id}/ack", msgH.AckDeliveries)
			r.Post("/rooms/{id}/invite", invH.Invite)

			r.Get("/invites", invH.ListPending)
			r.Post("/invites/{id}/accept", invH.Accept)
			r.Post("/invites/{id}/decline", invH.Decline)

			r.Get("/contacts", contactH.List)
			r.Post("/contacts/request", contactH.SendRequest)
			r.Post("/contacts/{id}/accept", contactH.Accept)
			r.Post("/contacts/{id}/decline", contactH.Decline)
			r.Delete("/contacts/{id}", contactH.Remove)

			r.Get("/dms", dmH.List)
			r.Post("/dms", dmH.Open)

			r.Get("/lounges", loungeH.List)
			r.Post("/lounges/{topic}/join", loungeH.Join)

			r.Get("/tables", tableH.List)
			r.Post("/tables/match", tableH.Match)
			r.Post("/tables/{id}/save", tableH.Save)

			r.Route("/admin", func(r chi.Router) {
				r.Use(adminH.RequireAdmin)

				r.Get("/overview", adminH.Overview)
				r.Get("/users", adminH.ListUsers)
				r.Patch("/users/{id}/role", adminH.SetUserRole)
				r.Delete("/users/{id}", adminH.DeleteUser)
				r.Get("/rooms", adminH.ListRooms)
				r.Delete("/rooms/{id}", adminH.DeleteRoom)
				r.Post("/rooms/sweep", adminH.SweepRooms)
				r.Get("/messages", adminH.ListMessages)
				r.Delete("/messages/{id}", adminH.DeleteMessage)
			})
		})
	})

	return r
}
