# Vessel Arrival & Cargo Clearance Workflow

The Go orchestrator listens to the monitoring service's gRPC alert stream. When a vessel crosses into the configured arrival zone, it runs customs verification, allocates a berth and terminal, schedules container records through REST, and publishes the consolidated vessel profile to GraphQL. The dashboard displays live AIS position updates and workflow progress.

## Run the live demo

From the repository root, start the services and the vessel simulator:

```powershell
docker compose --profile demo up --build
```

Open the dashboard through the API gateway at `http://localhost:8080/workflow/`. The orchestrator is also available directly at `http://localhost:9005/`. The simulator approaches the default port coordinates (latitude `51.95`, longitude `3.2`) and the workflow starts when it enters the five-kilometre arrival zone.

For a manual local run, start PostgreSQL and the four backend services, then run `go run .` from this folder. Start `go run ./cmd/server` and `go run ./cmd/simulator` from `Port-Monitoring` in separate terminals.

## Workflow sequence

1. `PortMonitoring.SubscribeAlerts` reports `VESSEL_ARRIVAL_ZONE_ENTERED` when an AIS vessel crosses the configured geofence.
2. The orchestrator reads the latest gRPC telemetry and estimates arrival time from the position and speed.
3. SOAP registers the vessel, submits its cargo declaration, verifies supporting documents, and validates clearance.
4. REST registers the vessel if needed, reserves an available berth, and creates expected container records.
5. The orchestrator synchronizes the vessel snapshot through the GraphQL service's internal endpoint and reads it back through GraphQL to verify the consolidated profile.
6. The dashboard updates from Server-Sent Events, polls the latest AIS position, and displays the vessel, ETA, customs status, berth, terminal, containers, and workflow timeline.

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
| `MONITORING_GRPC_ADDR` | `localhost:9004` | gRPC telemetry/alert service |
| `REST_BASE_URL` | `http://localhost:9001` | Port Management REST service |
| `SOAP_ENDPOINT` | `http://localhost:9003/ws` | Douane SOAP endpoint |
| `GRAPHQL_URL` | `http://localhost:9002/query` | GraphQL query endpoint |
| `GRAPHQL_SYNC_URL` | `http://localhost:9002/internal/workflows/vessel` | Private workflow-to-GraphQL update endpoint |
| `PORT_LATITUDE`, `PORT_LONGITUDE` | `51.95`, `3.2` | Arrival-zone center |
| `ARRIVAL_ZONE_RADIUS_KM` | `5` | Geofence radius |
| `DEMO_MODE` | `false` | If enabled, creates the configured default berth when no berth is available |

`GET /api/workflows` returns workflow snapshots, `GET /api/events` streams updates, and `GET /api/graphql/vessels/{id}` reads the consolidated profile back from GraphQL. The dashboard is at `/`.

The workflow state, monitoring readings, and GraphQL workflow snapshots are currently in memory for demonstration. Restarting those services clears their state. The demo profile and automatic berth creation are not intended as production identity or resource-management policies.
