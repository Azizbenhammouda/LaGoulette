package main

import (
	"PortManagement/berth"
	portcontainer "PortManagement/container"
	"PortManagement/truck"
	"PortManagement/vessel"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	dsn := os.Getenv("POSTGRES_CONFIG")
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Exec(`CREATE EXTENSION IF NOT EXISTS pgcrypto`).Error; err != nil {
		log.Fatal("failed to enable pgcrypto:", err)
	}
	if err := db.AutoMigrate(&vessel.Vessel{}); err != nil {
		log.Fatal("failed to migrate:", err)
	}
	if err := db.AutoMigrate(&berth.Berth{}); err != nil {
		log.Fatal("failed to migrate:", err)
	}
	if err := db.AutoMigrate(&portcontainer.Container{}); err != nil {
		log.Fatal("failed to migrate:", err)
	}
	if err := db.AutoMigrate(&truck.TruckAppointment{}); err != nil {
		log.Fatal("failed to migrate:", err)
	}
	vesselRepo := vessel.NewVesselRepository(db)
	vesselService := vessel.NewVesselService(vesselRepo)
	vesselHandler := vessel.NewVesselHandler(vesselService)
	berthRepo := berth.NewBerthRepository(db)
	berthService := berth.NewBerthService(berthRepo)
	berthHandler := berth.NewBerthHandler(berthService)
	containerRepo := portcontainer.NewContainerRepository(db)
	containerService := portcontainer.NewContainerService(containerRepo)
	containerHandler := portcontainer.NewContainerHandler(containerService)
	truckRepo := truck.NewAppointmentRepository(db)
	truckService := truck.NewAppointmentService(truckRepo, containerService)
	truckHandler := truck.NewAppointmentHandler(truckService)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/vessels", vesselHandler.Register)
	mux.HandleFunc("GET /api/vessels", vesselHandler.List)
	mux.HandleFunc("GET /api/vessels/in-port", vesselHandler.ListInPort)
	mux.HandleFunc("GET /api/vessels/{id}", vesselHandler.GetVessel)
	mux.HandleFunc("PATCH /api/vessels/{id}", vesselHandler.Update)
	mux.HandleFunc("DELETE /api/vessels/{id}", vesselHandler.Delete)
	mux.HandleFunc("POST /api/berths", berthHandler.Create)
	mux.HandleFunc("GET /api/berths", berthHandler.List)
	mux.HandleFunc("GET /api/berths/available", berthHandler.ListAvailable)
	mux.HandleFunc("GET /api/berths/{id}", berthHandler.Get)
	mux.HandleFunc("PATCH /api/berths/{id}", berthHandler.Update)
	mux.HandleFunc("DELETE /api/berths/{id}", berthHandler.Delete)
	mux.HandleFunc("POST /api/berth-reservations", berthHandler.ReserveBerth)
	mux.HandleFunc("GET /api/berth-reservations/{id}", berthHandler.GetReserve)
	mux.HandleFunc("DELETE /api/berth-reservations/{id}", berthHandler.ReleaseBerth)
	mux.HandleFunc("POST /api/containers", containerHandler.RegisterContainer)
	mux.HandleFunc("GET /api/containers", containerHandler.SearchContainers)
	mux.HandleFunc("GET /api/containers/{id}", containerHandler.GetContainer)
	mux.HandleFunc("PATCH /api/containers/{id}", containerHandler.UpdateContainer)
	mux.HandleFunc("PATCH /api/containers/{id}/status", containerHandler.ChangeStatus)
	mux.HandleFunc("DELETE /api/containers/{id}", containerHandler.Delete)
	mux.HandleFunc("POST /api/truck-appointments", truckHandler.RegisterAppointment)
	mux.HandleFunc("GET /api/truck-appointments", truckHandler.SearchAppointments)
	mux.HandleFunc("GET /api/truck-appointments/{id}", truckHandler.GetAppointment)
	mux.HandleFunc("PATCH /api/truck-appointments/{id}", truckHandler.UpdateAppointment)
	mux.HandleFunc("PATCH /api/truck-appointments/{id}/status", truckHandler.ChangeStatus)
	mux.HandleFunc("DELETE /api/truck-appointments/{id}", truckHandler.Delete)
	mux.HandleFunc("GET /api/containers/{id}/truck-appointments", truckHandler.ListByContainer)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	})
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "9001"
	}
	redisAddress := strings.TrimSpace(os.Getenv("REDIS_ADDR"))
	if redisAddress == "" {
		redisAddress = "localhost:6379"
	}
	redisTLSEnabled, err := strconv.ParseBool(envOrDefault("REDIS_TLS_ENABLED", "false"))
	if err != nil {
		log.Fatalf("REDIS_TLS_ENABLED must be true or false: %v", err)
	}
	cacheTTL, err := time.ParseDuration(envOrDefault("REDIS_CACHE_TTL", "60s"))
	if err != nil || cacheTTL <= 0 {
		log.Fatal("REDIS_CACHE_TTL must be a positive duration")
	}
	redisClient := newRedisClient(redisAddress, os.Getenv("REDIS_PASSWORD"), redisTLSEnabled)
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("close Redis client: %v", err)
		}
	}()
	fmt.Printf("REST service listening on :%s\n", port)
	err = http.ListenAndServe(":"+port, cacheSelectedReads(redisClient, cacheTTL, mux))
	if err != nil {
		log.Fatal(err)
	}
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
