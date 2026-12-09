package main

import (
	"context"
	"go_pan/internal/app"
	"go_pan/internal/config"
	"go_pan/internal/middlewares"
	"go_pan/internal/router"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	//1. init log
	config.InitLog()
	//2. connect to database
	db := config.InitDb()

	//3. create factory
	factory := app.NewFactory(db)
	//4. init repo and services
	if err := factory.InitService(); err != nil {
		slog.Error("initialize services failed", "err", err)
		os.Exit(1)
	}

	engine := gin.New()
	engine.MaxMultipartMemory = 15 << 20
	engine.Use(middlewares.RequestLog())
	engine.Use(middlewares.Recovery())
	engine.Use(middlewares.SecurityHeaders())
	engine.Use(middlewares.CORS())
	engine.Use(middlewares.ErrorHandler())

	//5.regiest routes
	router.RegisterV1(engine, factory.Services())

	ip := os.Getenv("HOST_IP")
	port := os.Getenv("HOST_PORT")
	addr := ip + ":" + port
	if addr == "" {
		addr = ":9090"
	}
	conf := &http.Server{
		Addr:    addr,
		Handler: engine.Handler(),
	}
	//start server
	go func() {
		if err := conf.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("ListenAndServe error", "err", err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("Shutdown Server ...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conf.Shutdown(ctx); err != nil {
		slog.Error("Server Shutdown:", "err", err)
	}
	slog.Info("Server exiting")
}
