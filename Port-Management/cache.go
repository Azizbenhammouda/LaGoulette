package main

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const cacheVersionKey = "port-management:cache:version"

type cachedResponse struct {
	Status int         `json:"status"`
	Header http.Header `json:"header"`
	Body   []byte      `json:"body"`
}

func newRedisClient(address, password string, tlsEnabled bool) *redis.Client {
	options := &redis.Options{Addr: address, Password: password}
	if tlsEnabled {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			host = address
		}
		options.TLSConfig = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	}
	return redis.NewClient(options)
}

func cacheSelectedReads(client *redis.Client, ttl time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !isCacheableRead(req) || client == nil {
			serveAndInvalidate(w, req, client, next)
			return
		}

		ctx := req.Context()
		version, err := client.Get(ctx, cacheVersionKey).Result()
		if err == redis.Nil {
			version = "0"
		} else if err != nil {
			log.Printf("read Redis cache version: %v", err)
			serveAndInvalidate(w, req, client, next)
			return
		}
		hash := sha256.Sum256([]byte(req.Method + ":" + req.URL.RequestURI()))
		key := "port-management:read:" + version + ":" + hex.EncodeToString(hash[:])
		data, err := client.Get(ctx, key).Bytes()
		if err == nil {
			var cached cachedResponse
			if err := json.Unmarshal(data, &cached); err == nil {
				copyHeaders(w.Header(), cached.Header)
				w.WriteHeader(cached.Status)
				if _, err := w.Write(cached.Body); err != nil {
					log.Printf("write cached HTTP response: %v", err)
				}
				return
			}
			log.Printf("decode cached HTTP response for %s", req.URL.Path)
		} else if err != redis.Nil {
			log.Printf("read Redis response cache: %v", err)
		}

		capture := newResponseCapture()
		next.ServeHTTP(capture, req)
		if capture.status >= http.StatusOK && capture.status < http.StatusMultipleChoices {
			encoded, err := json.Marshal(cachedResponse{
				Status: capture.status,
				Header: capture.header,
				Body:   capture.body,
			})
			if err != nil {
				log.Printf("encode HTTP response for Redis cache: %v", err)
			} else if err := client.Set(ctx, key, encoded, ttl).Err(); err != nil {
				log.Printf("write Redis response cache: %v", err)
			}
		}
		capture.flush(w)
	})
}

func serveAndInvalidate(w http.ResponseWriter, req *http.Request, client *redis.Client, next http.Handler) {
	capture := newResponseCapture()
	next.ServeHTTP(capture, req)
	if client != nil && req.Method != http.MethodGet && capture.status >= http.StatusOK &&
		capture.status < http.StatusMultipleChoices {
		if err := client.Incr(req.Context(), cacheVersionKey).Err(); err != nil {
			log.Printf("invalidate Redis read cache after %s %s: %v", req.Method, req.URL.Path, err)
		}
	}
	capture.flush(w)
}

func isCacheableRead(req *http.Request) bool {
	if req.Method != http.MethodGet {
		return false
	}
	for _, prefix := range []string{"/api/vessels", "/api/containers", "/api/berths"} {
		if req.URL.Path == prefix || strings.HasPrefix(req.URL.Path, prefix+"/") {
			return true
		}
	}
	return false
}

type responseCapture struct {
	header http.Header
	body   []byte
	status int
}

func newResponseCapture() *responseCapture {
	return &responseCapture{header: make(http.Header)}
}

func (w *responseCapture) Header() http.Header {
	return w.header
}

func (w *responseCapture) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *responseCapture) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.body = append(w.body, body...)
	return len(body), nil
}

func (w *responseCapture) flush(destination http.ResponseWriter) {
	copyHeaders(destination.Header(), w.header)
	if w.status == 0 {
		w.status = http.StatusOK
	}
	destination.WriteHeader(w.status)
	if _, err := destination.Write(w.body); err != nil {
		log.Printf("write HTTP response: %v", err)
	}
}

func copyHeaders(destination, source http.Header) {
	for key, values := range source {
		destination[key] = append([]string(nil), values...)
	}
}
