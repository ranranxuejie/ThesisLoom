package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"thesisloom/internal/api"
	"thesisloom/internal/workflow"
)

func main() {
	host := flag.String("host", "127.0.0.1", "dashboard host")
	port := flag.Int("port", 18765, "dashboard port")
	interaction := flag.String("interaction", "web", "workflow interaction mode (web|cli)")
	flag.Parse()

	mode := strings.ToLower(strings.TrimSpace(*interaction))
	if mode != "cli" {
		mode = "web"
	}

	ctx, stopSig := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSig()

	go func() {
		for ctx.Err() == nil {
			if err := workflow.RunWorkflowSafely(ctx, mode); err == nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
			}
		}
	}()

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	httpSrv := &http.Server{
		Addr:    addr,
		Handler: api.NewHandler(),
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	}()

	fmt.Printf("| Backend running at http://%s\n", addr)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "| [ERROR] HTTP server exited: %v\n", err)
		os.Exit(1)
	}
}
