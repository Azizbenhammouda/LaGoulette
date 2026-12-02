# Technical documentation

One contract per service protocol.

| Protocol | Service | Contract |
| --- | --- | --- |
| REST | Port-Management | [openapi.yaml](openapi.yaml) (OpenAPI 3.0) |
| SOAP | Douane | [douane.wsdl](douane.wsdl) (WSDL 1.1) |
| GraphQL | Port-Analytics | [schema.graphqls](../Port-Analytics/graph/schema.graphqls) (SDL) |
| gRPC | Port-Monitoring | [monitoring.proto](../Port-Monitoring/proto/monitoring/v1/monitoring.proto) (Protocol Buffers) |

## REST: `openapi.yaml`

Covers every route of Port-Management: vessels, berths, berth reservations,
containers and truck appointments, with request and response schemas, status
codes and business rules (status transitions, slot limits, etc.).

To view it, paste the file into https://editor.swagger.io or open it with any
OpenAPI viewer (VS Code "OpenAPI (Swagger) Editor" extension, Redoc, Postman import).

## SOAP: `douane.wsdl`

Spring-WS generates this WSDL at runtime from
[douane.xsd](../Douane/src/main/resources/xsd/douane.xsd). This file is a copy of
what the service serves at `http://localhost:9003/ws/douane.wsdl`.

Operations: `RegisterVessel`, `SubmitCustomsDeclaration`,
`VerifyCustomsDeclaration`, `ValidateCargoClearance`, `GetVesselHistory`.

If the XSD changes, refresh the copy with the service running:

```powershell
Invoke-WebRequest http://localhost:9003/ws/douane.wsdl -OutFile docs/douane.wsdl
```

## GraphQL and gRPC

The SDL and `.proto` files already live next to the code that generates from them,
so they are linked here rather than copied.
