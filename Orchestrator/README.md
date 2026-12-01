# Vessel Arrival & Cargo Clearance Workflow

The Go orchestrator consumes monitoring alerts from Kafka. When a vessel crosses into the configured arrival zone, it reads the latest telemetry synchronously over gRPC, runs customs verification, allocates a berth and terminal, schedules container records through REST, and publishes the consolidated vessel profile to GraphQL. Workflow snapshots and vessel profiles are durable in PostgreSQL, lifecycle events are written through a PostgreSQL outbox to Kafka, and Redis provides workflow/profile caching and expiring alert deduplication. The dashboard displays live AIS position updates and workflow progress.

## Run the live demo

From the repository root, start the services and the vessel simulator:

```powershell
docker compose --profile demo up --build
```

Open the dashboard through the API gateway at `http://localhost:8080/workflow/`. The orchestrator is also available directly at `http://localhost:9005/`. The simulator approaches the default port coordinates (latitude `51.95`, longitude `3.2`) and the workflow starts when it enters the five-kilometre arrival zone.

For a manual local run, start PostgreSQL, Kafka, Redis, and the backend services, set `POSTGRES_CONFIG` to the local PostgreSQL DSN, then run `go run .` from this folder. Start `go run ./cmd/server` and `go run ./cmd/simulator` from `Port-Monitoring` in separate terminals.

## Workflow sequence

1. Port Monitoring publishes operational alerts to Kafka topic `monitoring.alerts`; the orchestrator consumes `VESSEL_ARRIVAL_ZONE_ENTERED` using its configured consumer group.
2. The orchestrator reads the latest telemetry synchronously over gRPC and estimates arrival time from the position and speed.
3. SOAP registers the vessel, submits its cargo declaration, verifies supporting documents, and validates clearance.
4. REST registers the vessel if needed, reserves an available berth, and creates expected container records.
5. The orchestrator synchronizes the vessel snapshot through the GraphQL service's internal endpoint and reads it back through GraphQL to verify the consolidated profile.
6. Every durable workflow snapshot also creates a PostgreSQL outbox record, which is published to Kafka topic `workflow.events`. Events contain `eventId`, `alertId`, `type` (`workflow.started`, `workflow.updated`, `workflow.completed`, or `workflow.failed`), timestamp, and workflow snapshot; consumers should deduplicate by `eventId` because outbox delivery is at least once. The dashboard updates from Server-Sent Events, polls the latest AIS position, and displays the vessel, ETA, customs status, berth, terminal, containers, and workflow timeline.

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
| `GRAPHQL_SYNC_URL` | `http://localhost:9002/internal/workflows/vessel` | Private workflow-to-GraphQL update endpoint |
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

`GET /api/workflows` returns workflow snapshots, `GET /api/events` streams updates, and `GET /api/graphql/vessels/{id}` reads the consolidated profile back from GraphQL. The dashboard is at `/`.

PostgreSQL is the source of truth for orchestrator workflow snapshots and registered vessel profiles. Redis is a rebuildable cache; its alert deduplication keys expire after `ALERT_DEDUP_TTL`. The monitoring service's latest telemetry and GraphQL analytics snapshots remain in memory. The demo profile and automatic berth creation are not intended as production identity or resource-management policies.
