package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestSelectedReadCacheServesCachedResponseAndInvalidatesAfterWrite(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	})
	requestCount := 0
	handler := cacheSelectedReads(client, time.Minute, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		if req.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		_, _ = fmt.Fprintf(w, `{"count":%d}`, requestCount)
	}))

	get := func() *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/containers?status=EXPECTED", nil))
		return response
	}
	first := get()
	second := get()
	if requestCount != 1 || first.Body.String() != second.Body.String() ||
		second.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("read response was not cached: calls=%d first=%s second=%s", requestCount, first.Body, second.Body)
	}

	writeResponse := httptest.NewRecorder()
	handler.ServeHTTP(writeResponse, httptest.NewRequest(http.MethodPost, "/api/vessels", nil))
	if writeResponse.Code != http.StatusCreated {
		t.Fatalf("expected successful write, got %d", writeResponse.Code)
	}
	third := get()
	if requestCount != 3 || third.Body.String() == first.Body.String() {
		t.Fatalf("successful write did not invalidate selected reads: calls=%d body=%s", requestCount, third.Body)
	}
}

func TestReadCacheOnlyIncludesPortResourceEndpoints(t *testing.T) {
	for _, path := range []string{
		"/api/vessels",
		"/api/vessels/in-port",
		"/api/containers?status=EXPECTED",
		"/api/berths/available",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if !isCacheableRead(req) {
			t.Errorf("expected %s to be cacheable", path)
		}
	}
	for _, path := range []string{"/healthz", "/api/workflows", "/api/vesselss"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if isCacheableRead(req) {
			t.Errorf("expected %s not to be cacheable", path)
		}
	}
}
