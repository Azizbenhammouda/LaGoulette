# Smart Port API Gateway

This small Go gateway provides one entry point for the project's HTTP APIs and gRPC monitoring service. It has no service registry or load balancer: destinations and path mappings are configured in `config.yaml`.

## Run

Start the backend services first, then from this directory run:

```powershell
go run .
```

The gateway listens on `:8080` by default. Configuration is read from `config.yaml` in the current directory; set `GATEWAY_CONFIG` to use another file. The same listener accepts HTTP/1.1 and cleartext HTTP/2 (h2c), so HTTP routes and gRPC calls share one port.

The current routes are:

| Gateway address | Backend | Behavior |
| --- | --- | --- |
| `/api/...` | REST service at `localhost:9001` | Preserves the request path |
| `/graphql/...` | GraphQL service at `localhost:9002` | Removes the `/graphql` prefix |
| `/soap/ws/...` | SOAP service at `localhost:9003` | Maps to `/ws/...` |
| `/workflow/...` | Go orchestrator at `localhost:9005` | Removes the `/workflow` prefix; workflow APIs, SSE stream and gRPC telemetry bridge used by the Vue frontend |
| gRPC methods | Monitoring service at `localhost:9004` | Proxies the monitoring service's three RPCs |
| `GET /healthz` | Gateway | Returns `200 ok` |

For gRPC, connect the generated monitoring client to `localhost:8080` using plaintext transport credentials. The gateway's gRPC proxy is intentionally specific to this project's `PortMonitoring` contract; add forwarding methods if that contract gains RPCs.

The HTTP route `response_header_timeout` defaults to 15 seconds. The gateway deliberately does not set whole-request read/write timeouts because the gRPC telemetry and alert streams are long-lived.

## Test

From this directory:

```powershell
go test ./...
go vet ./...
```
