# Port Monitoring gRPC service

The service receives real-time vessel, truck, and container-crane telemetry over gRPC. It keeps the latest reading per asset in memory and pushes detected operational alerts to streaming subscribers.

## Run the service

Requires Go 1.26.5 or later:

```powershell
go run ./cmd/server
```

By default, the gRPC server listens on `:9004`, matching the API gateway's configured gRPC upstream port. Set `GRPC_ADDR` to override the listen address.

## Run the simulator

In another terminal:

```powershell
go run ./cmd/simulator
```

The simulator streams sample vessel, truck, and crane readings continuously and prints alerts as they are detected. Press Ctrl+C to stop it. Set `GRPC_ADDR` to change the simulator's target address.

## gRPC contract

The contract is in [proto/monitoring/v1/monitoring.proto](proto/monitoring/v1/monitoring.proto):

- `StreamTelemetry`: client-streaming telemetry ingestion; returns accepted and alert counts when the stream closes.
- `SubscribeAlerts`: server-streaming operational alerts, optionally filtered by asset ID.
- `GetLatestTelemetry`: fetches the latest reading for an asset.

Telemetry is validated for a supported asset type, timestamp, finite measurements, valid GPS coordinates, non-negative speed, and valid heading. Out-of-order readings for an asset are rejected.

Alerts include unexpected vessel stops, abnormally high vessel or truck speed, and crane fault/offline status. Latest readings and active subscribers are in-memory; restarting the service clears that state.

Regenerate the checked-in Go bindings after editing the protobuf contract:

```powershell
protoc -I proto -I <protobuf-include-dir> --go_out=. --go_opt=module=portMonitoring --go-grpc_out=. --go-grpc_opt=module=portMonitoring proto\monitoring\v1\monitoring.proto
```

## Test

```powershell
go test ./...
```
