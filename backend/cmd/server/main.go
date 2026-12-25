package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"jianyun/backend/internal/api"
	"jianyun/backend/internal/config"
	"jianyun/backend/internal/sse"
	"jianyun/backend/internal/storage"
	"jianyun/backend/internal/store"
)

func main() {
	cfg := config.Load()

	if cfg.APIToken == "jianyun-dev-token" {
		log.Println("[WARN] Using default API_TOKEN=jianyun-dev-token. Set a strong API_TOKEN before deploying publicly.")
	}

	st, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer st.Close()

	obj, err := storage.New(context.Background(), cfg)
	if err != nil {
		log.Fatalf("init storage: %v", err)
	}

	broker := sse.NewBroker()
	srv := api.NewServer(cfg, st, obj, broker)

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("简云 (Jianyun) server listening on http://0.0.0.0:%s (db=%s, storage=%s)", cfg.Port, st.Driver(), obj.Mode())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	log.Println("简云 server stopped.")
}
