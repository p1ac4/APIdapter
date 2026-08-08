package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/p1ac4/APIdapter/internal/adapter"
	"github.com/p1ac4/APIdapter/internal/config"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help":
			writeUsage(stdout)
			return 0
		case "-v", "--version":
			_, _ = fmt.Fprintln(stdout, version)
			return 0
		}
	}
	command := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = args[0]
		args = args[1:]
	}

	switch command {
	case "serve":
		return runServe(args, stdout, stderr)
	case "validate-config":
		return runValidateConfig(args, stdout, stderr)
	case "version":
		if len(args) != 0 {
			_, _ = fmt.Fprintln(stderr, "version does not accept arguments")
			return 2
		}
		_, _ = fmt.Fprintln(stdout, version)
		return 0
	case "help":
		return runHelp(args, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n", command)
		writeUsage(stderr)
		return 2
	}
}

func runServe(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	configPath := flags.String("config", "", "path to JSON configuration")
	listenAddress := flags.String("listen", "", "override loopback listen address, including port")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeServeUsage(stdout)
			return 0
		}
		_, _ = fmt.Fprintf(stderr, "serve: %v\n", err)
		writeServeUsage(stderr)
		return 2
	}
	if flags.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "serve does not accept positional arguments")
		return 2
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	if strings.TrimSpace(*listenAddress) != "" {
		cfg.Listen = strings.TrimSpace(*listenAddress)
		if err := cfg.Validate(); err != nil {
			_, _ = fmt.Fprintf(stderr, "configuration error: %v\n", err)
			return 1
		}
	}

	logger := log.New(stderr, "apidapter: ", log.LstdFlags)
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 180 * time.Second,
	}
	store := adapter.NewReasoningStore(cfg.State.TTL, cfg.State.MaxEntries, cfg.State.MaxBytes)
	handler := adapter.New(&http.Client{Transport: transport}, cfg.UpstreamURL, store, logger)
	server := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownContext.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			logger.Printf("shutdown_error type=%T", err)
		}
	}()

	_, _ = fmt.Fprintf(stdout, "APIdapter %s listening on http://%s\n", version, cfg.Listen)
	logger.Printf("upstream=%s state_ttl=%s state_max_entries=%d state_max_bytes=%d", cfg.UpstreamURL, cfg.State.TTL, cfg.State.MaxEntries, cfg.State.MaxBytes)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Printf("server_error type=%T", err)
		return 1
	}
	return 0
}

func runValidateConfig(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-config", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	configPath := flags.String("config", "", "path to JSON configuration")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeValidateUsage(stdout)
			return 0
		}
		_, _ = fmt.Fprintf(stderr, "validate-config: %v\n", err)
		writeValidateUsage(stderr)
		return 2
	}
	if flags.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "validate-config does not accept positional arguments")
		return 2
	}
	if _, err := config.Load(*configPath); err != nil {
		_, _ = fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "configuration is valid")
	return 0
}

func runHelp(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeUsage(stdout)
		return 0
	}
	if len(args) > 1 {
		_, _ = fmt.Fprintln(stderr, "help accepts at most one command")
		return 2
	}
	switch args[0] {
	case "serve":
		writeServeUsage(stdout)
	case "validate-config":
		writeValidateUsage(stdout)
	case "version":
		_, _ = fmt.Fprintln(stdout, "usage: apidapter version")
	default:
		_, _ = fmt.Fprintf(stderr, "unknown help topic %q\n", args[0])
		return 2
	}
	return 0
}

func writeUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "APIdapter — Raycast to DeepSeek V4 Flash compatibility runtime")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Usage:")
	_, _ = fmt.Fprintln(w, "  apidapter [serve] [flags]")
	_, _ = fmt.Fprintln(w, "  apidapter validate-config [flags]")
	_, _ = fmt.Fprintln(w, "  apidapter version")
	_, _ = fmt.Fprintln(w, "  apidapter help [command]")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Global flags:")
	_, _ = fmt.Fprintln(w, "  -h, --help       show help")
	_, _ = fmt.Fprintln(w, "  -v, --version    show version")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Run 'apidapter help serve' for listener and configuration options.")
}

func writeServeUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: apidapter [serve] [flags]")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Flags:")
	_, _ = fmt.Fprintln(w, "  --config path    load strict JSON configuration")
	_, _ = fmt.Fprintln(w, "  --listen address override the loopback listen address and port")
	_, _ = fmt.Fprintf(w, "                   default: %s\n", config.DefaultListenAddress)
	_, _ = fmt.Fprintln(w, "  -h, --help       show serve help")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "JSON keys:")
	_, _ = fmt.Fprintln(w, "  listen           loopback address and port")
	_, _ = fmt.Fprintln(w, "  upstream_url     fixed to the official DeepSeek Chat Completions endpoint in v0.1.0")
	_, _ = fmt.Fprintln(w, "  state.ttl        reasoning replay lifetime, for example 30m")
	_, _ = fmt.Fprintln(w, "  state.max_entries maximum retained tool-call IDs")
	_, _ = fmt.Fprintln(w, "  state.max_bytes  maximum retained reasoning bytes")
}

func writeValidateUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: apidapter validate-config [flags]")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Flags:")
	_, _ = fmt.Fprintln(w, "  --config path    validate this strict JSON configuration; defaults are checked when omitted")
	_, _ = fmt.Fprintln(w, "  -h, --help       show validate-config help")
}
