package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"xom-agent/internal/agentruntime"
	"xom-agent/internal/auth"
	"xom-agent/internal/phase00"
	"xom-agent/internal/projects"
	"xom-agent/internal/storage"
	"xom-agent/internal/workerrpc"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "owner" && os.Args[2] == "setup-token" {
		if err := printSetupCode(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 {
		os.Exit(phase00.CLI(os.Args[1:], os.Stdout, os.Stderr))
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func printSetupCode() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := storage.Open(ctx, storage.DatabasePath)
	if err != nil {
		return err
	}
	defer db.Close()
	code, err := auth.New(db).IssueSetupCode(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, code)
	return err
}

func run() error {
	startup, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := storage.Open(startup, storage.DatabasePath)
	if err != nil {
		cancelStartup()
		return err
	}
	defer db.Close()
	runtime, err := agentruntime.New(startup, db, workerrpc.NewClient("01"), workerrpc.NewClient("02"))
	cancelStartup()
	if err != nil {
		return err
	}
	runtime.WorkspaceRoot = "/data/workspaces"
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	runtimeDone := make(chan struct{})
	go func() {
		defer close(runtimeDone)
		runtime.Run(ctx)
	}()
	defer func() { stop(); <-runtimeDone }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		var version string
		status := "available"
		code := http.StatusOK
		if err := db.QueryRowContext(ctx, "SELECT sqlite_version()").Scan(&version); err != nil {
			status = "unavailable"
			code = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"sqlite": status})
	})
	mux.HandleFunc("/api/", http.NotFound)
	owner := auth.New(db)
	owner.Register(mux)
	projects.Register(mux, db, owner)
	runtime.Register(mux, owner)
	mux.Handle("/", http.FileServer(http.Dir("/app/web")))

	server := &http.Server{
		Addr:              ":8080",
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       45 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			// Radix Dialog adds a stylesheet element to lock background scrolling.
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src-elem 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
			mux.ServeHTTP(w, r)
		}),
	}

	closed := make(chan error, 1)
	go func() {
		log.Print("xóm Agent listening on :8080")
		closed <- server.ListenAndServe()
	}()

	select {
	case err := <-closed:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return err
		}
		if err := <-closed; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}

	return nil
}
