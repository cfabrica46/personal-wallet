package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"personal-wallet/server/internal/httpapi"
	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func main() {
	dbPath := flag.String("db", "wallet.db", "SQLite path (synthetic data only)")
	addr := flag.String("addr", "127.0.0.1:8787", "Loopback listen address")
	static := flag.String("static", "../web/dist", "Built frontend directory")
	dev := flag.Bool("dev", false, "Allow Vite on exact loopback origins")
	devPort := flag.Int("dev-port", 5173, "Exact Vite port (only with -dev)")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
		log.Fatal("addr must use a loopback host")
	}
	if _, err := os.Stat(*static + "/index.html"); err != nil && !*dev {
		log.Fatal("build frontend first, or use -dev")
	}
	db, err := sqlite.Open(*dbPath)
	if err != nil {
		log.Fatal("database initialization failed")
	}
	defer db.Close()
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal("cannot listen on local address")
	}
	origin := "http://" + listener.Addr().String()
	origins, err := localOrigins(listener.Addr().String(), *dev, *devPort)
	if err != nil {
		listener.Close()
		log.Fatal("invalid local origin configuration")
	}
	server := &http.Server{Handler: httpapi.New(ledger.NewService(db), origins, *static), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		<-signals.Done()
		defer close(shutdownDone)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()
	fmt.Println("Personal Wallet (synthetic evaluation):", origin)
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal("server stopped unexpectedly")
	}
	if signals.Err() != nil {
		<-shutdownDone
	}
}
