FROM golang:1.26-alpine AS build

WORKDIR /workspace
COPY Port-Monitoring /workspace/Port-Monitoring
COPY api-gateway /workspace/api-gateway
WORKDIR /workspace/api-gateway
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api-gateway .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api-gateway /app/api-gateway
COPY --from=build /workspace/api-gateway/config.yaml /app/config.yaml
ENV GATEWAY_CONFIG=/app/config.yaml
EXPOSE 8080
ENTRYPOINT ["/app/api-gateway"]
