package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gbootcms/bootstrap"
	"gbootcms/config"
)

func main() {
	cfg := config.Load("config/config.json")

	app, err := bootstrap.Boot(cfg)
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer app.Close()

	srv := &http.Server{
		Addr:    app.Addr,
		Handler: app.Engine,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("收到關閉信號，正在優雅關閉伺服器...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("伺服器強制關閉", "error", err)
	}

	slog.Info("Gbootcms 已安全退出")
}
