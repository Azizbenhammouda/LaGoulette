package main

import (
	"errors"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"portMonitoring/gen/monitoring/v1"
	"portMonitoring/monitoring"

	"google.golang.org/grpc"
)

func main() {
	address := os.Getenv("GRPC_ADDR")
	if address == "" {
		address = ":9004"
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatalf("listen on %s: %v", address, err)
	}

	server := grpc.NewServer()
	monitoringv1.RegisterPortMonitoringServer(server, monitoring.NewService())
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stopped)

	go func() {
		<-stopped
		gracefulStop := make(chan struct{})
		go func() {
			server.GracefulStop()
			close(gracefulStop)
		}()
		select {
		case <-gracefulStop:
		case <-time.After(10 * time.Second):
			server.Stop()
		}
	}()

	log.Printf("gRPC port monitoring listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		log.Fatalf("serve gRPC: %v", err)
	}
}
