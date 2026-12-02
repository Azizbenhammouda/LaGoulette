# Built from the repository root: Port-Analytics imports Port-Monitoring's gRPC client.
FROM golang:1.26-alpine AS build

WORKDIR /workspace
COPY Port-Monitoring /workspace/Port-Monitoring
COPY Port-Analytics /workspace/Port-Analytics
WORKDIR /workspace/Port-Analytics
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/port-analytics .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/port-analytics /usr/local/bin/port-analytics

EXPOSE 9002
ENTRYPOINT ["/usr/local/bin/port-analytics"]
