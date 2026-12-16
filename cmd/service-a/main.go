// Service A: validates the zipcode input and forwards it to Service B.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/rafaelevangelista/observability-otel/internal/telemetry"
)

var zipcodeRe = regexp.MustCompile(`^\d{8}$`)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdown, err := telemetry.Init(ctx, "service-a")
	if err != nil {
		log.Fatalf("telemetry: %v", err)
	}

	serviceB := envOr("SERVICE_B_URL", "http://service-b:8081")
	client := &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport), Timeout: 15 * time.Second}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /", func(w http.ResponseWriter, r *http.Request) {
		// Decoding into a string rejects non-string "cep" values (e.g. numbers).
		var in struct {
			CEP string `json:"cep"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !zipcodeRe.MatchString(in.CEP) {
			http.Error(w, "invalid zipcode", http.StatusUnprocessableEntity)
			return
		}

		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, serviceB+"/weather/"+in.CEP, nil)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("service-b: %v", err)
			http.Error(w, "service b unavailable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	})

	addr := ":" + envOr("PORT", "8080")
	srv := &http.Server{Addr: addr, Handler: otelhttp.NewHandler(mux, "service-a")}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
		shutdown(sctx)
	}()
	log.Printf("service-a listening on %s", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
