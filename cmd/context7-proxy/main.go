package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"context7-proxy/internal/config"
	"context7-proxy/internal/proxy"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	settings, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	logger := log.New(os.Stderr, "context7-proxy ", log.LstdFlags|log.LUTC)
	transport := proxy.NewTransport(proxy.TransportOptions{
		MaxIdleConns:        settings.MaxIdleConns,
		MaxIdleConnsPerHost: settings.MaxIdleConnsPerHost,
		MaxConnsPerHost:     settings.MaxConnsPerHost,
	})
	defer transport.CloseIdleConnections()
	handler, err := proxy.NewHandler(proxy.Options{
		UpstreamBaseURL: settings.UpstreamBaseURL,
		UpstreamAPIKey:  settings.UpstreamAPIKey,
		ProxyAPIKey:     settings.ProxyAPIKey,
		Transport:       transport,
		Logger:          logger,
	})
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              settings.Address(),
		Handler:           handler,
		ReadHeaderTimeout: settings.ServerReadHeaderTimeout,
		ReadTimeout:       settings.ServerReadTimeout,
		IdleTimeout:       settings.ServerIdleTimeout,
	}

	logger.Printf("listening on %s", settings.Address())
	logger.Printf("forwarding supported ctx7 requests to %s", settings.UpstreamBaseURL)
	if settings.ProxyAPIKey == "" && !settings.IsLoopback() {
		logger.Printf("WARNING: CONTEXT7_PROXY_API_KEY is unset on a non-loopback listener")
	}
	return serveUntilSignal(server, logger)
}

func serveUntilSignal(server *http.Server, logger *log.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Printf("shutdown signal received")
		if err := server.Shutdown(context.Background()); err != nil {
			return err
		}
		err := <-serverErrors
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
