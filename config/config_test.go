package config

import (
	"os"
	"reflect"
	"testing"
)

func TestConfig(t *testing.T) {
	// Start with known defaults even if the developer runs an exporter locally.
	for _, k := range []string{"PORT", "ENABLE_CACHE", "METRICS_CACHE_TTL", "DISCOVERY_CACHE_TTL", "MAX_RETRIES", "CACHE_MAX_SIZE", "INITIAL_BACKOFF_MS"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("RAILWAY_API_KEY", "test")
	t.Setenv("ENVIRONMENT_TARGETS", " p:e , q : f ")
	c, err := GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Targets, []EnvironmentTarget{{"p", "e"}, {"q", "f"}}) || c.Port != "9090" || !c.EnableCache || c.MetricsCacheTTL != 30 || c.DiscoveryCacheTTL != 300 || c.MaxRetries != 3 || c.CacheMaxSize != 10000 || c.InitialBackoff != 100 {
		t.Fatal("configuration defaults or targets changed")
	}
	t.Setenv("ENABLE_CACHE", "false")
	if c, err = GetConfig(); err != nil || c.EnableCache {
		t.Fatal("failed to disable cache")
	}
	for _, tc := range [][2]string{{"PORT", "65536"}, {"PORT", "abc"}, {"PORT", "0"}, {"METRICS_CACHE_TTL", "-1"}, {"DISCOVERY_CACHE_TTL", "0"}, {"MAX_RETRIES", "11"}, {"CACHE_MAX_SIZE", "0"}, {"ENABLE_CACHE", "maybe"}, {"ENVIRONMENT_TARGETS", "p:"}, {"ENVIRONMENT_TARGETS", "a:b:c"}, {"ENVIRONMENT_TARGETS", "p:e,"}, {"ENVIRONMENT_TARGETS", ""}, {"RAILWAY_API_KEY", ""}} {
		t.Run(tc[0]+"="+tc[1], func(t *testing.T) {
			t.Setenv(tc[0], tc[1])
			if tc[1] == "" {
				os.Unsetenv(tc[0])
			}
			if _, err := GetConfig(); err == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
}
