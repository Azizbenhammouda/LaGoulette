FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/port-analytics .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/port-analytics /usr/local/bin/port-analytics

EXPOSE 9002
ENTRYPOINT ["/usr/local/bin/port-analytics"]
