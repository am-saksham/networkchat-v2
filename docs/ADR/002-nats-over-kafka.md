# ADR 002: NATS JetStream over Apache Kafka

## Status
Accepted

## Context
We need durable, at-least-once message persistence and consumer-group semantics to decouple the WebSocket write path from PostgreSQL inserts, while keeping total VM memory under ~1 GB.

## Decision
Use NATS Server with JetStream enabled (`-js`) instead of Apache Kafka.

## Consequences
- **Memory:** ~50 MB RAM for NATS JetStream vs 1.5–2 GB RAM for Kafka + KRaft/ZooKeeper.
- **Operations:** Single binary with built-in durable streams, `AckWait`, `MaxDeliver`, and wildcard subject routing (`messages.room.>`).
- **Trade-off:** Kafka ecosystem tooling (Kafka Connect, ksqlDB) is not available, which is unnecessary for a single-team messaging platform.
