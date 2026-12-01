FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/port-monitoring ./cmd/server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/port-monitoring-simulator ./cmd/simulator

FROM gcr.io/distroless/static-debian12:nonroot AS server
COPY --from=build /out/port-monitoring /port-monitoring
EXPOSE 9004
ENTRYPOINT ["/port-monitoring"]

FROM gcr.io/distroless/static-debian12:nonroot AS simulator
COPY --from=build /out/port-monitoring-simulator /port-monitoring-simulator
ENTRYPOINT ["/port-monitoring-simulator"]
