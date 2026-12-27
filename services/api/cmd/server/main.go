package main

import (
	"io/fs"
	"log"
	"net/http"
	"time"

	api "github.com/cartodeck/cartodeck/services/api"
	"github.com/cartodeck/cartodeck/services/api/internal/blob"
	"github.com/cartodeck/cartodeck/services/api/internal/config"
	"github.com/cartodeck/cartodeck/services/api/internal/handlers"
	"github.com/cartodeck/cartodeck/services/api/internal/store"
	"github.com/prometheus/client_golang/prometheus"
)

func main() {
	cfg := config.Load()

	st, err := store.Open(cfg.DBDriver, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	bl, err := blob.NewLocalFSStore(cfg.LocalDataDir)
	if err != nil {
		log.Fatalf("open blob store: %v", err)
	}

	var webFS fs.FS
	if sub, err := fs.Sub(api.WebDistFS, "webdist"); err == nil {
		if _, err := fs.Stat(sub, "index.html"); err == nil {
			webFS = sub
		}
	}

	srv := handlers.NewServer(cfg, st, bl, webFS, prometheus.DefaultRegisterer)
	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("CartoDeck server listening on :%s (db=%s, blob=%s, ui_embedded=%t)",
		cfg.Port, cfg.DBDriver, cfg.BlobBackend, webFS != nil)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server: %v", err)
	}
}
