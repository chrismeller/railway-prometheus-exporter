package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mykalmachon/railway-prometheus-exporter/cache"
	"github.com/mykalmachon/railway-prometheus-exporter/collector"
	"github.com/mykalmachon/railway-prometheus-exporter/config"
	"github.com/mykalmachon/railway-prometheus-exporter/railway"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func TestIndex(t *testing.T) {
	w := httptest.NewRecorder()
	indexHandler(&config.Config{RailwayApiKey: "private-token"})(w, httptest.NewRequest("GET", "/", nil))
	var index IndexResponse
	if json.Unmarshal(w.Body.Bytes(), &index) != nil || index.Endpoints["metrics"] != "/metrics" || strings.Contains(w.Body.String(), "private-token") {
		t.Fatal("unexpected index")
	}
}

func TestConcurrentScrapes(t *testing.T) {
	// Exercise the real HTTP exposition handler with a primed cache. Docker tests
	// exercise cold discovery and the production API transport.
	store := cache.NewCache()
	defer store.Close()
	store.Set("env_info:e", &railway.EnvironmentInfo{ID: "e", Name: "prod", ProjectID: "p"}, time.Hour)
	var svc railway.ServiceNode
	svc.Node.ID = "s"
	svc.Node.Name = "backend"
	store.Set("project_services:p", []railway.ServiceNode{svc}, time.Hour)
	store.Set("service_info:s", &railway.ServiceInfo{Project: railway.ProjectInfo{Name: "example"}}, time.Hour)
	store.Set("metrics:e:s", map[string]float64{"CPU_USAGE": 0.5, "CPU_LIMIT": 2, "MEMORY_USAGE_GB": 1, "MEMORY_LIMIT_GB": 2, "NETWORK_RX_GB": 3, "NETWORK_TX_GB": 4}, time.Hour)
	c := railway.NewClientWithCache("test", store, railway.CacheTTLConfig{EnableCache: true}, railway.RetryConfig{})
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(collector.NewRailwayCollector(c, []config.EnvironmentTarget{{ProjectID: "p", EnvironmentID: "e"}}))
	h := promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
	golden, err := os.ReadFile("tests/testdata/services.prom")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
			var lines []string
			for _, line := range strings.Split(w.Body.String(), "\n") {
				if strings.Contains(line, "railway_service_") {
					lines = append(lines, line)
				}
			}
			if w.Code != 200 || strings.Join(lines, "\n")+"\n" != string(golden) || !strings.Contains(w.Body.String(), "\nrailway_exporter_last_scrape_success ") {
				t.Errorf("unexpected scrape: %s", w.Body.String())
			}
		})
	}
	wg.Wait()
}
