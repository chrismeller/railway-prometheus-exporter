package railway

import (
	"fmt"
	"github.com/mykalmachon/railway-prometheus-exporter/cache"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const environment = `{"data":{"environment":{"id":"e","name":"prod","projectId":"p"}}}`

func TestRetryPolicy(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		attempts int
		success  bool
	}{
		{"rate limited", 429, "", 2, true}, {"internal error", 500, "", 2, true}, {"unavailable", 503, "", 2, true},
		{"exhausted", 502, "", 2, false}, {"unauthorized", 401, "", 1, false},
		{"malformed", 200, "{", 1, false}, {"graphql", 200, `{"errors":[{"message":"denied"}]}`, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) > 1 && tc.success {
					fmt.Fprint(w, environment)
					return
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			c := NewClient("test")
			c.endpoint = server.URL
			c.retryConfig = RetryConfig{MaxRetries: 1}
			env, _, err := c.GetEnvironmentInfo("e")
			if (err == nil) != tc.success || calls.Load() != int32(tc.attempts) || tc.success && env.ProjectID != "p" {
				t.Fatalf("calls=%d env=%v error=%v", calls.Load(), env, err)
			}
		})
	}
}

func TestTransportFailures(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer s.Close()
	c := NewClient("test")
	c.endpoint = s.URL
	c.retryConfig = RetryConfig{}
	c.httpClient.Timeout = 25 * time.Millisecond
	if _, _, err := c.GetEnvironmentInfo("e"); err == nil {
		t.Fatal("expected timeout")
	}
	s.Close()
	if _, _, err := c.GetEnvironmentInfo("e"); err == nil {
		t.Fatal("expected connection failure")
	}
}

func TestMetricsCache(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"data":{"metrics":[{"measurement":"CPU_USAGE","values":[{"ts":1,"value":0},{"ts":2,"value":%d}]}]}}`, calls.Add(1))
	}))
	defer s.Close()
	store := cache.NewCache()
	defer store.Close()
	c := NewClientWithCache("test", store, CacheTTLConfig{EnableCache: true, MetricsTTL: time.Hour}, RetryConfig{})
	c.endpoint = s.URL
	for _, tc := range []struct {
		env, id string
		hit     bool
		want    float64
	}{
		{"e", "a", false, 1}, {"e", "a", true, 1}, {"e", "b", false, 2}, {"f", "a", false, 3},
	} {
		m, hit, err := c.GetMetrics(tc.env, tc.id)
		if err != nil || hit != tc.hit || m[MetricCPUUsage] != tc.want {
			t.Fatalf("%+v: %v hit=%v err=%v", tc, m, hit, err)
		}
	}
	c.cacheTTLs.EnableCache = false
	for _, want := range []float64{4, 5} {
		m, hit, err := c.GetMetrics("e", "a")
		if err != nil || hit || m[MetricCPUUsage] != want {
			t.Fatal("cache not bypassed")
		}
	}
}

func TestEmptyProject(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"project":{"services":{"edges":[]}}}}`)
	}))
	defer s.Close()
	c := NewClient("test")
	c.endpoint = s.URL
	services, _, err := c.GetProjectServices("empty")
	if err != nil || len(services) != 0 {
		t.Fatalf("services=%v error=%v", services, err)
	}
}
