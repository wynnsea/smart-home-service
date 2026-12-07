package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"smart_home_service/internal/config"
	"smart_home_service/internal/httpapi"
	"smart_home_service/internal/mqtt"
	"smart_home_service/internal/scheduler"
	"smart_home_service/internal/store"
	"smart_home_service/internal/ws"
)

func main() {
	cfg := config.Load()

	st, err := store.NewSQLiteStore(cfg.DBPath)
	if err != nil {
		log.Fatalf("gagal membuka database: %v", err)
	}
	defer func() { _ = st.Close() }()

	hub := ws.NewHub()
	pub := mqtt.NewBridge(cfg, st, hub)
	defer pub.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sched := scheduler.New(st, pub, hub, cfg.Timezone)
	go sched.Start(ctx)

	handler := httpapi.NewServer(st, pub, hub, cfg.APIToken)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("smart_home_service berjalan di :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("mematikan server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
