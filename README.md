# NetworkChat v2

A horizontally-scalable, real-time messaging platform built with **Go**, **WebSockets + Protobuf**, **Valkey**, **NATS JetStream**, **PostgreSQL**, **Caddy**, and **React + TypeScript** (with Tauri desktop support).

Designed to combine **instant group & DM messaging** with **zero long-term server message pileup** (Store-and-Forward + on-device IndexedDB), **auto-sharded Vibe Lounges**, and **4–8 person interest-matched Tables**.

---

## Key Features

- **Store-and-Forward Messaging + On-Device History (Zero DB Pileup)**
  - Direct messages and private rooms are buffered in **PostgreSQL** only until all recipients acknowledge delivery (`POST /api/v1/rooms/{id}/ack`), then automatically deleted from the server (with a 30-day fallback TTL for offline users).
  - Delivered messages are stored locally in the user's browser via **IndexedDB** (`networkchat-history`), with one-click **Export / Import JSON backup** in **Profile**.
- **Live Vibe Lounges (24h Ephemeral + Auto-Sharding + Auto Slow-Mode)**
  - Curated topic lounges (`#general`, `#tech-builders`, `#gaming`, `#music`, `#late-night`) capped at **200 active users per shard** (overflowing automatically to `#<topic>-2`, etc.).
  - Messages are stored **only in Valkey** (last 50 messages, 24h TTL) — zero PostgreSQL writes.
  - Exceeding **30 messages/minute** automatically enables a **5-second slow-mode cooldown** (`Slow mode · 5s`).
- **Join a Table (4–8 Person Micro-Rooms)**
  - Pick 1–2 mood/interest tags (`Coding`, `Movies`, `Late Night`, `Vent`, `Gaming`, `Music`, `AI & Tech`, `Random`) and get matched into a **2-hour ephemeral 4–8 person room** with an icebreaker prompt.
  - Any member can click **Save Room** to convert the table into a permanent private room backed by Store-and-Forward.
- **Friends & 1-on-1 Direct Messages**
  - Send, accept, decline, and remove friend requests with profile photos, online presence dots, and 1-click private DMs.
- **Real-Time State Sync & Desktop Notifications**
  - Friend requests, removals, room invites, DMs, and profile updates sync instantaneously across connected clients via **Valkey Pub/Sub** (`sync:user:<id>` & `sync:all`).
  - Top-right in-app notification banners + native **macOS / Desktop Notification Center** alerts.
- **Admin Control Center (`/admin`)**
  - Role-based access control (`role = 'admin'`, auto-promoted via `ADMIN_USERNAMES`) with live stats, user role management, room/DM cleanup, manual lifecycle sweep, and message moderation.
- **Modern UI**
  - **Poppins** typography, Light / Dark / System color-scheme support, and a 4-panel messenger layout.

---

## Architecture

```mermaid
flowchart TB
    subgraph Clients["Client Tier"]
        Browser["React 19 + Vite + Zustand (SPA)"]
        Desktop["Tauri Desktop App"]
    end

    subgraph Edge["Edge Tier — Caddy"]
        Caddy["Caddy Reverse Proxy (:443 / :8088)\n• TLS termination\n• /ws/* → round-robin WS gateways\n• /api/* → Core API\n• /* → /srv/web static SPA"]
    end

    subgraph Compute["Compute Tier — Go"]
        GW1["WS Gateway #1 (:8080)"]
        GW2["WS Gateway #2 (:8080)"]
        API["Core API (:9090)"]
    end

    subgraph Data["Data Tier"]
        Valkey["Valkey\n• Pub/Sub fan-out (room:*, sync:*)\n• Lounge 50-msg ring-buffer (24h TTL)\n• Online presence & rate limiting"]
        NATS["NATS JetStream\n• Durable MESSAGES stream\n• persist-worker consumer"]
        PG["PostgreSQL\n• Users, Contacts, Rooms, Tables\n• Partitioned messages & pending ACKs"]
    end

    subgraph Observe["Observability"]
        Prom["Prometheus (:9091)"]
        Graf["Grafana (:3000)"]
    end

    Browser & Desktop -->|"WSS / HTTPS"| Caddy
    Caddy -->|"/ws/*"| GW1 & GW2
    Caddy -->|"/api/*"| API

    GW1 & GW2 <-->|"Pub/Sub + Valkey"| Valkey
    GW1 & GW2 -->|"Publish (DMs/Private)"| NATS
    NATS -->|"persist-worker"| API
    API -->|"SQL"| PG
    API <-->|"Presence / Lounges / Sync"| Valkey

    GW1 & GW2 & API -.->|"/metrics"| Prom
    Prom -.-> Graf
```

### How Messages Flow

1. **DMs & Private Rooms (Store-and-Forward):**
   - `Client` → `WSS (Protobuf)` → `Gateway` → **Valkey Pub/Sub** (`room:<id>`) for instant live delivery + **NATS JetStream** (`MESSAGES`) → `API persist-worker` → **PostgreSQL** (`messages` + `message_pending_deliveries`).
   - Once recipients receive the message and call `POST /api/v1/rooms/{id}/ack`, PostgreSQL deletes the message and delivery records while clients keep their copy in **IndexedDB**.
2. **Vibe Lounges (Ephemeral):**
   - `Client` → `WSS (Protobuf)` → `Gateway` → **Valkey Pub/Sub** (`room:lounge:*`) + **Valkey List** (`LPUSH` / `LTRIM 0 49` / `EXPIRE 24h`), bypassing NATS and PostgreSQL completely.

---

## Repository Structure

```text
networkchat-v2/
├── cmd/
│   ├── api/                 # Core REST API, NATS persist-worker & lifecycle sweepers
│   ├── gateway/             # Stateless WebSocket gateway (read/write pump + Hub)
│   └── migrate/             # Standalone SQL migration runner
├── internal/
│   ├── api/                 # Chi router, auth, users, rooms, lounges, tables, contacts, DMs, admin
│   ├── auth/                # JWT issuance/validation & HTTP auth middleware
│   ├── config/              # Env configuration loader
│   ├── gateway/             # Hub, Conn, Protobuf frame handler, Valkey Fanout
│   ├── lounge/              # Valkey 24h ring-buffer & auto slow-mode logic
│   ├── metrics/             # Prometheus metrics
│   ├── presence/            # Valkey TTL online presence tracker
│   ├── proto/               # chat.proto & generated Go/TS Protobuf bindings
│   ├── queue/               # NATS JetStream stream, producer, and consumer
│   ├── ratelimit/           # Valkey sliding-window Lua rate limiter
│   └── store/               # PostgreSQL stores & embedded SQL migrations (001–009)
├── web/
│   ├── src/
│   │   ├── components/      # IconRail, ConversationList, LoungesPanel, TablesPanel,
│   │   │                    # RoomList, ContactsPanel, AccountPanel, MessageList,
│   │   │                    # MessageInput, ChatHeader, RoomInfoPanel, NotificationToast
│   │   ├── hooks/           # useWebSocket.ts (auto-reconnect, DM auto-join, sync events)
│   │   ├── lib/             # api.ts, codec.ts, localHistory.ts (IndexedDB)
│   │   ├── pages/           # AuthPage, ChatPage, AdminPage
│   │   └── stores/          # authStore, chatStore, roomStore, notificationStore, themeStore
│   └── src-tauri/           # Tauri desktop wrapper
├── deploy/                  # Dockerfiles (Dockerfile.api, Dockerfile.gateway)
├── Caddyfile                # Edge reverse proxy & static file server
├── docker-compose.yml       # Full 9-service stack
└── Makefile                 # Build, test, proto, and Docker helpers
```

---

## Quick Start

### Prerequisites
- **Docker & Docker Compose**
- **Go 1.24+** & **Node.js 20+** (for local builds/dev)

### 1. Configure Environment
Create a `.env` file in `networkchat-v2/` (or export variables):

```env
PG_PASSWORD=your_postgres_password
JWT_SECRET=your_long_random_jwt_secret
ADMIN_USERNAMES=saksham,am_saksham
```

### 2. Build the Frontend & Start the Full Stack

```bash
cd web
npm install
npm run build
cd ..

docker compose up --build -d
```

Open **`https://localhost`** in your browser (accept the self-signed local TLS cert from Caddy).

### Services & Ports
| Service | Port / URL | Purpose |
| :--- | :--- | :--- |
| **Caddy (App + API + WS)** | `https://localhost` (`:443`), `http://127.0.0.1:8088` | Main web app, `/api/*`, `/ws/*` |
| **Core API** | `:9090` (internal) | REST API + NATS persist worker |
| **WS Gateways (×2)** | `:8080` (internal) | Binary Protobuf WebSockets |
| **PostgreSQL** | `:5432` | Users, rooms, contacts, pending deliveries |
| **Valkey** | `:6379` | Pub/Sub, presence, rate limits, lounge buffers |
| **NATS JetStream** | `:4222` | Durable message ingestion |
| **Prometheus** | `http://localhost:9091` | Metrics scraping |
| **Grafana** | `http://localhost:3000` | Dashboards |

---

## Useful Commands

```bash
# Build Go binaries (api, gateway, migrate)
make build

# Run Go tests with race detector
make test

# Regenerate Go & TypeScript Protobuf bindings
make proto

# Run frontend dev server (proxies /api and /ws to Caddy on 127.0.0.1:8088)
make web-dev

# Inspect PostgreSQL users
docker compose exec -T postgres psql -U chat -d networkchat -c "SELECT id, username, display_name, role FROM users;"
```

---

## API Overview

| Method & Path | Description |
| :--- | :--- |
| `POST /api/v1/auth/register`, `login`, `refresh` | Authentication & JWT cookie refresh |
| `GET`, `PATCH /api/v1/users/me` | Get or update username, display name, and avatar |
| `GET /api/v1/users/online`, `GET /api/v1/users/{id}` | Live presence & public user profile |
| `GET`, `POST /api/v1/rooms`, `DELETE /api/v1/rooms/{id}` | Custom public/private channels |
| `GET /api/v1/rooms/{id}/messages` | Fetch pending messages (or Valkey lounge buffer) |
| `POST /api/v1/rooms/{id}/ack` | Acknowledge delivery (triggers Store-and-Forward purge) |
| `GET /api/v1/lounges`, `POST /api/v1/lounges/{topic}/join` | List Vibe Lounges & auto-assign shard (`< 200` users) |
| `GET /api/v1/tables`, `POST /api/v1/tables/match`, `POST /api/v1/tables/{id}/save` | Match 4–8 person 2h Tables & save to permanent private room |
| `GET /api/v1/contacts`, `POST /api/v1/contacts/request`, `accept`, `decline`, `DELETE` | Friend requests & contacts |
| `GET`, `POST /api/v1/dms` | List or open 1-on-1 DM threads |
| `GET/PATCH/DELETE /api/v1/admin/*` | Admin Control Center endpoints (`role = 'admin'`) |
| `WSS /ws/connect` | Binary Protobuf WebSocket endpoint |

---

## Benchmarks & Telemetry

Measured locally against the full Docker Compose stack (**2 × 64 MiB** Go WebSocket gateways behind Caddy, Valkey, NATS JetStream, and PostgreSQL) using [`cmd/loadtest`](file:///Volumes/SSD_MAC/NetworkChat/networkchat-v2/cmd/loadtest/main.go) and **Prometheus / Grafana**.

### End-to-End Load Test (`./bin/loadtest`)
| Concurrent Conns | Failed Conns | Fan-Out Throughput | Connect p95 | Send → ACK p95 | End-to-End Fan-Out p95 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **100** | `0` | `1,699 deliveries/sec` | `141.1 ms` | `4.9 ms` | **`10.7 ms`** |
| **250** | `0` | `10,981 deliveries/sec` | `237.8 ms` | `6.2 ms` | **`13.1 ms`** |
| **500** | `0` | **`41,664 deliveries/sec`** | `242.4 ms` | `40.5 ms` | **`51.9 ms`** |

### Server-Side Telemetry (Prometheus / Grafana) & Durability Check
- **Gateway Processing p95 (`300` concurrent connections, `54.8 msg/s` peak):** **`4.84 ms – 7.14 ms`** steady-state (`13.0 ms` initial ramp-up).
- **NATS → PostgreSQL Zero-Loss Durability Check (`50` connections in `bench-room`):** **`300` / `300`** messages durably consumed and persisted with zero drops (`4.87 ms – 4.99 ms` steady-state gateway p95).

### Reproduce Locally
```bash
ulimit -n 65536
make build
set -a && . ./.env && set +a

# Ephemeral Valkey Lounge fan-out benchmark (500 concurrent WebSockets)
./bin/loadtest -conns 500 -duration 20s -interval 6s -room lounge:late-night

# NATS JetStream -> PostgreSQL persistence durability check
./bin/loadtest -conns 50 -duration 30s -interval 5s -room bench-room
```
