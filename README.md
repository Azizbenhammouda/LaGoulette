# SmartPort — microservices platform

```
 Browser ──► frontend (Vue 3 + nginx, :3000)
                │  /api  /graphql  /soap  /workflow
                ▼
           API gateway (Go, :8080)  ── HTTP/1.1 + h2c gRPC on one port
     ┌──────────┬──────────┼──────────────┬──────────────┐
     ▼          ▼          ▼              ▼              ▼
 Port-Mgmt   Analytics*   Douane      Orchestrator   Port-Monitoring
  REST        GraphQL     SOAP         (Go)            gRPC
  :9001       :9002       :9003        :9005           :9004
   │  Redis read cache                 │  ▲ gRPC (sync)  │
   ▼                                   │  └──────────────┘
 PostgreSQL ◄──────────────────────────┤  Kafka: monitoring.alerts ──► orchestrator
 Redis ◄── workflow cache + alert dedup┘  Kafka: workflow.events  ◄── orchestrator (outbox)

 * Analytics (GraphQL) reads REST, SOAP, the orchestrator and the gRPC alert stream on each query.
```

| Service | Protocol | Role |
| --- | --- | --- |
| `Port-Management` | REST | Vessels, berths, berth reservations, containers, truck appointments (PostgreSQL, Redis read cache) |
| `Port-Analytics` | GraphQL | Aggregation layer: resolves every field live from Port-Management (REST), Douane (SOAP), the orchestrator (berth links) and Port-Monitoring (gRPC alert stream); stores nothing |
| `Douane` | SOAP (Spring-WS) | Customs vessel registration, declarations, verification, clearance |
| `Port-Monitoring` | gRPC | AIS/equipment telemetry ingest, alert detection, publishes alerts to Kafka |
| `Orchestrator` | Kafka in, gRPC/SOAP/REST/GraphQL out | Vessel-arrival workflow; PostgreSQL is the source of truth, Redis the fast cache + dedup |
| `api-gateway` | HTTP + gRPC | Single entry point |
| `frontend` | Vue 3 / Vite / nginx | Operations UI; all calls go through the gateway |

## Run everything (Docker Desktop)

```powershell
docker compose --profile demo up -d --build
```

- **Frontend:** http://localhost:3000
- **Gateway:** http://localhost:8080 (e.g. `/api/vessels`, `/graphql/` playground, `/soap/ws/douane.wsdl`, `/workflow/api/workflows`)

The `demo` profile starts a simulator that sails vessel `MSC-042` into the arrival zone (~30 s). The orchestrator then runs the full workflow: Kafka alert → gRPC telemetry → SOAP customs → REST berth and containers → GraphQL. You can watch it on the *Arrival workflows* page. To replay it:

```powershell
docker compose restart monitoring-simulator
```

Stop with `docker compose --profile demo down` (add `-v` to also wipe PostgreSQL data).

## Frontend development

```powershell
cd frontend
npm install
npm run dev      # http://localhost:5173, proxies to the gateway on :8080
```

## Tests

```powershell
cd Orchestrator; go test ./...      # same for api-gateway, Port-Management, Port-Analytics, Port-Monitoring
cd Douane; mvn test
```

`aws-architecture/` is a Terraform template for a possible AWS deployment; it is not used by the local setup.
