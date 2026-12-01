FROM golang:1.26-alpine AS build

WORKDIR /workspace
COPY Port-Monitoring /workspace/Port-Monitoring
COPY Orchestrator /workspace/Orchestrator
WORKDIR /workspace/Orchestrator
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/orchestrator .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates wget
COPY --from=build /out/orchestrator /usr/local/bin/orchestrator

EXPOSE 9005
ENTRYPOINT ["/usr/local/bin/orchestrator"]
