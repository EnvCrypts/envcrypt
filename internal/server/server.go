package server

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/vijayvenkatj/envcrypt/database"
	"github.com/vijayvenkatj/envcrypt/internal/config"
	dbdriver "github.com/vijayvenkatj/envcrypt/internal/db/driver"
)

const (
	maxBodyBytes     = 32 << 20
	maxAuthBodyBytes = 64 << 10
)

type Server struct {
	HttpServer *http.Server
}

func NewServer(cfg *config.Config) *Server {
	driverName, err := dbdriver.SQLDriverName(cfg.DatabaseDriver)
	if err != nil {
		log.Fatal(err)
	}

	conn, err := sql.Open(driverName, cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Cannot connect to db:", err)
	}
	if dbdriver.IsSQLite(cfg.DatabaseDriver) {
		conn.SetMaxOpenConns(1)
		if _, err := conn.Exec("PRAGMA foreign_keys = ON"); err != nil {
			log.Fatal("Cannot enable sqlite foreign keys:", err)
		}
	} else {
		conn.SetMaxOpenConns(25)
		conn.SetMaxIdleConns(25)
		conn.SetConnMaxIdleTime(5 * time.Minute)
	}
	if err := conn.Ping(); err != nil {
		log.Fatal("Cannot connect to db:", err)
	}

	dbQueries := database.New(conn)

	debug := cfg.Env != "production"
	router := NewRouter(dbQueries, conn, debug)
	handler := RequestMiddleware(router)
	return &Server{
		HttpServer: &http.Server{
			Addr:              cfg.Addr,
			Handler:           http.MaxBytesHandler(handler, maxBodyBytes),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       2 * time.Minute,
			MaxHeaderBytes:    32 << 10,
		},
	}
}

func (s *Server) Start() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errs := make(chan error, 1)
	go func() { errs <- s.HttpServer.ListenAndServe() }()
	log.Printf("Server listening on %s", s.HttpServer.Addr)

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		log.Print("Server shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.HttpServer.Shutdown(shutdownCtx)
	}
}
