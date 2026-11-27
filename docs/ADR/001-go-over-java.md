# ADR 001: Go over Java for the Backend Monorepo

## Status
Accepted

## Context
NetworkChat v1 used Java 21 with raw `ServerSocket` + one OS thread per client connection. Scaling to tens of thousands of concurrent WebSocket connections on a small VM requires low per-connection memory overhead and fast container startup.

## Decision
Use Go in a single monorepo (`cmd/api`, `cmd/gateway`, `cmd/migrate`) sharing `internal/` packages.

## Consequences
- **Memory:** ~40 MB/pod vs ~280 MB/pod for a JVM container; goroutines start at a few KB of stack.
- **Simplicity:** Single static binaries built into `scratch` Docker images with zero runtime dependencies.
- **Velocity:** One backend language eliminates context switching across the WebSocket gateway, REST API, and background NATS consumer.
