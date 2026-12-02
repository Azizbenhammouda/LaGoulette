# Vessel Arrival & Cargo Clearance Workflow

The Go orchestrator consumes monitoring alerts from Kafka. When a vessel crosses into the configured arrival zone, it reads the latest telemetry synchronously over gRPC, runs customs verification, allocates a berth and terminal, schedules container records through REST, and verifies the consolidated vessel profile through GraphQL. Workflow snapshots and vessel profiles are durable in PostgreSQL, lifecycle events are written through a PostgreSQL outbox to Kafka, and Redis provides workflow/profile caching and expiring alert deduplication. The Vue 3 frontend in `../frontend` displays live AIS position updates and workflow progress through the API gateway.

## Run the live demo

From the repository root, start the services and the vessel simulator:

```powershell
docker compose --profile demo up --build
```

Open the frontend at `http://localhost:3000` (Arrival workflows page). The orchestrator API is reachable through the gateway at `http://localhost:8080/workflow/api/...` and directly at `http://localhost:9005/api/...`. To replay the arrival, run `docker compose restart monitoring-simulator`. The simulator approaches the default port coordinates (latitude `51.95`, longitude `3.2`) and the workflow starts when it enters the five-kilometre arrival zone.

For a manual local run, start PostgreSQL, Kafka, Redis, and the backend services, set `POSTGRES_CONFIG` to the local PostgreSQL DSN, then run `go run .` from this folder. Start `go run ./cmd/server` and `go run ./cmd/simulator` from `Port-Monitoring` in separate terminals.

## Workflow sequence

1. Port Monitoring publishes operational alerts to Kafka topic `monitoring.alerts`; the orchestrator consumes `VESSEL_ARRIVAL_ZONE_ENTERED` using its configured consumer group.
2. The orchestrator reads the latest telemetry synchronously over gRPC and estimates arrival time from the position and speed.
3. SOAP registers the vessel, submits its cargo declaration, verifies supporting documents, and validates clearance.
4. REST registers the vessel if needed, reserves an available berth, and creates expected container records.
5. The orchestrator queries the GraphQL service, which aggregates the vessel on demand from REST (vessel, containers), SOAP (customs clearance) and this orchestrator's workflow record (berth), and verifies that berth, clearance and containers are all consistent.
6. Every durable workflow snapshot also creates a PostgreSQL outbox record, which is published to Kafka topic `workflow.events`. Events contain `eventId`, `alertId`, `type` (`workflow.started`, `workflow.updated`, `workflow.completed`, or `workflow.failed`), timestamp, and workflow snapshot; consumers should deduplicate by `eventId` because outbox delivery is at least once. The frontend updates from Server-Sent Events, polls the latest AIS position, and displays the vessel, ETA, customs status, berth, terminal, containers, and workflow timeline.

The demo profile defaults to AIS asset `MSC-042`, IMO `1234567`, and three general-cargo containers. Register another vessel profile before its AIS asset reaches the arrival zone:

```powershell
Invoke-RestMethod -Method Post -Uri http://localhost:8080/workflow/api/vessel-profiles `
  -ContentType 'application/json' `
  -Body '{"assetId":"SHIP-009","imo":"7654321","name":"Cargo Ship 9","flag":"Panama","vesselType":"Container Ship","cargoDescription":"General cargo","documentReference":"DOC-009","containers":[{"containerNumber":"SPT765432101","cargoType":"GENERAL"}]}'
```

## Configuration and endpoints

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `:9005` | Orchestrator HTTP listen address |
| `MONITORING_GRPC_ADDR` | `localhost:9004` | gRPC synchronous telemetry reads |
| `REST_BASE_URL` | `http://localhost:9001` | Port Management REST service |
| `SOAP_ENDPOINT` | `http://localhost:9003/ws` | Douane SOAP endpoint |
| `GRAPHQL_URL` | `http://localhost:9002/query` | GraphQL query endpoint |
| `POSTGRES_CONFIG` | Required | PostgreSQL DSN for durable workflow snapshots, vessel profiles, and Kafka outbox |
| `REDIS_ADDR` | `localhost:6379` | Workflow/profile cache and alert deduplication |
| `REDIS_PASSWORD` | empty | Redis password; set for authenticated deployments |
| `REDIS_TLS_ENABLED` | `false` | Enable TLS for Redis connections |
| `REDIS_CACHE_TTL` | `60s` | Time to cache each workflow snapshot |
| `ALERT_DEDUP_TTL` | `24h` | Expiration for Redis alert fingerprints |
| `KAFKA_BROKERS` | `localhost:9092` | Comma-separated Kafka broker addresses |
| `KAFKA_ALERTS_TOPIC` | `monitoring.alerts` | Monitoring alert input topic |
| `KAFKA_WORKFLOW_EVENTS_TOPIC` | `workflow.events` | Workflow lifecycle event output topic |
| `KAFKA_CONSUMER_GROUP` | `smartport-orchestrator` | Consumer group for arrival processing |
| `KAFKA_TLS_ENABLED` | `false` | Enable TLS for Kafka connections |
| `PORT_LATITUDE`, `PORT_LONGITUDE` | `51.95`, `3.2` | Arrival-zone center |
| `ARRIVAL_ZONE_RADIUS_KM` | `5` | Geofence radius |
| `DEMO_MODE` | `false` | If enabled, creates the configured default berth when no berth is available |

`GET /api/workflows` returns workflow snapshots, `GET /api/events` streams updates, and `GET /api/graphql/vessels/{id}` reads the consolidated profile back from GraphQL. `GET /api/config` returns the port coordinates and arrival-zone radius for the frontend map. The orchestrator creates its Kafka topics at startup (`KAFKA_TOPIC_PARTITIONS`, default 3; `KAFKA_REPLICATION_FACTOR`, default 1) so the consumer group always gets partitions assigned.

PostgreSQL is the source of truth for orchestrator workflow snapshots and registered vessel profiles. Redis is a rebuildable cache; its alert deduplication keys expire after `ALERT_DEDUP_TTL`. The monitoring service's latest telemetry remains in memory; the GraphQL service stores nothing and reads every field from its owning service. The demo profile and automatic berth creation are not intended as production identity or resource-management policies.
