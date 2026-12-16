// Service B: orchestrates ViaCEP + WeatherAPI and returns temperatures in C/F/K.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/rafaelevangelista/observability-otel/internal/telemetry"
	"github.com/rafaelevangelista/observability-otel/internal/weather"
)

type response struct {
	City  string  `json:"city"`
	TempC float64 `json:"temp_C"`
	TempF float64 `json:"temp_F"`
	TempK float64 `json:"temp_K"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdown, err := telemetry.Init(ctx, "service-b")
	if err != nil {
		log.Fatalf("telemetry: %v", err)
	}

	client := weather.NewClient(os.Getenv("WEATHER_API_KEY"))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /weather/{cep}", func(w http.ResponseWriter, r *http.Request) {
		cep := r.PathValue("cep")
		if !weather.ValidZipcode(cep) {
			http.Error(w, "invalid zipcode", http.StatusUnprocessableEntity)
			return
		}
		city, err := client.City(r.Context(), cep)
		if errors.Is(err, weather.ErrZipcodeNotFound) {
			http.Error(w, "can not find zipcode", http.StatusNotFound)
			return
		}
		if err != nil {
			log.Printf("viacep: %v", err)
			http.Error(w, "location lookup failed", http.StatusBadGateway)
			return
		}
		c, err := client.TempC(r.Context(), city)
		if err != nil {
			log.Printf("weatherapi: %v", err)
			http.Error(w, "weather lookup failed", http.StatusBadGateway)
			return
		}
		t := weather.Convert(c)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response{City: city, TempC: t.C, TempF: t.F, TempK: t.K})
	})

	addr := ":" + envOr("PORT", "8081")
	srv := &http.Server{Addr: addr, Handler: otelhttp.NewHandler(mux, "service-b")}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
		shutdown(sctx)
	}()
	log.Printf("service-b listening on %s", addr)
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
