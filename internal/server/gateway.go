package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/dooservice/gitd/internal/metrics"
)

// Gateway is where gitd answers: its Unix socket, and its metrics when an address is given.
type Gateway struct {
	Version        string
	Socket         string
	MetricsAddress string
	Metrics        *metrics.Metrics
	API            http.Handler
}

// Serve answers until ctx ends.
func (gateway *Gateway) Serve(ctx context.Context) error {
	listener, err := listen(gateway.Socket)
	if err != nil {
		return err
	}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	onSocket := &http.Server{Handler: gateway.API, Protocols: protocols, ReadHeaderTimeout: 10 * time.Second}
	stopOnDone(ctx, onSocket)
	if gateway.MetricsAddress != "" {
		go gateway.serveMetrics()
	}
	slog.Info("gitd listening", "socket", gateway.Socket, "version", gateway.Version)
	if err := onSocket.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (gateway *Gateway) serveMetrics() {
	handler := promhttp.HandlerFor(gateway.Metrics.Registry, promhttp.HandlerOpts{})
	metricsServer := &http.Server{Addr: gateway.MetricsAddress, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	if err := metricsServer.ListenAndServe(); err != nil {
		slog.Error("metrics not served", "address", gateway.MetricsAddress, "error", err)
	}
}

// stopOnDone shuts answering down when ctx ends, giving calls half a minute to finish.
func stopOnDone(ctx context.Context, answering *http.Server) {
	go func() {
		<-ctx.Done()
		stopping, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = answering.Shutdown(stopping)
	}()
}
