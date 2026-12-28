package config

import (
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":8080" || len(c.Backends) != 1 || c.Backends[0].Kind != "mock" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestRoutingSettings(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{
		"ROUTING_POLICY": "least_outstanding", "MAX_RETRIES": "3", "MAX_QUEUE": "10",
		"REQUEST_TIMEOUT": "30s", "HEALTH_INTERVAL": "1s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.RoutingPolicy != "least_outstanding" || c.MaxRetries != 3 || c.MaxQueue != 10 ||
		c.RequestTimeout != 30*time.Second || c.HealthInterval != time.Second {
		t.Fatalf("unexpected: %+v", c)
	}
	d, _ := LoadFrom(env(nil))
	if d.RoutingPolicy != "round_robin" || d.MaxRetries != 1 || d.MaxQueue != 128 {
		t.Fatalf("unexpected defaults: %+v", d)
	}
}

func TestKafkaSettings(t *testing.T) {
	d, _ := LoadFrom(env(nil))
	if len(d.KafkaBrokers) != 0 || d.KafkaTopic != DefaultKafkaTopic {
		t.Fatalf("kafka should be disabled by default: %+v", d)
	}
	c, err := LoadFrom(env(map[string]string{"KAFKA_BROKERS": "k1:9092, k2:9092", "KAFKA_TOPIC": "t"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.KafkaBrokers) != 2 || c.KafkaBrokers[1] != "k2:9092" || c.KafkaTopic != "t" {
		t.Fatalf("unexpected: %+v", c)
	}
}

func TestBrowserUISettings(t *testing.T) {
	d, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.CORSOrigins) != 0 || !d.AllowBackendPin {
		t.Fatalf("defaults: CORS must be off and pinning on, got %+v / %v", d.CORSOrigins, d.AllowBackendPin)
	}
	c, err := LoadFrom(env(map[string]string{"CORS_ALLOWED_ORIGINS": "http://localhost:5173, https://ui.example.com ,", "ALLOW_BACKEND_PIN": "false"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.CORSOrigins) != 2 || c.CORSOrigins[0] != "http://localhost:5173" || c.CORSOrigins[1] != "https://ui.example.com" || c.AllowBackendPin {
		t.Fatalf("unexpected: %+v pin=%v", c.CORSOrigins, c.AllowBackendPin)
	}
	if _, err := LoadFrom(env(map[string]string{"ALLOW_BACKEND_PIN": "sometimes"})); err == nil {
		t.Fatal("expected an error for a non-boolean ALLOW_BACKEND_PIN")
	}
}

func TestAllowedOrigins(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{"WS_ALLOWED_ORIGINS": "localhost:5173, example.com ,"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.AllowedOrigins) != 2 || c.AllowedOrigins[0] != "localhost:5173" || c.AllowedOrigins[1] != "example.com" {
		t.Fatalf("origins = %v", c.AllowedOrigins)
	}
}

func TestMultipleBackends(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{
		"BACKENDS":                    "vllm, triton",
		"BACKEND_VLLM_URL":            "http://vllm:8000",
		"BACKEND_VLLM_MODEL":          "tiny",
		"BACKEND_VLLM_TIMEOUT":        "30s",
		"BACKEND_VLLM_WEIGHT":         "3",
		"BACKEND_VLLM_MAX_CONCURRENT": "8",
		"BACKEND_TRITON_URL":          "http://triton:8000",
	}))
	if err != nil {
		t.Fatal(err)
	}
	v := c.Backends[0]
	if v.Name != "vllm" || v.Timeout != 30*time.Second || v.Weight != 3 || v.MaxConcurrent != 8 || v.Model != "tiny" {
		t.Fatalf("unexpected vllm config: %+v", v)
	}
	if c.Backends[1].Name != "triton" || c.Backends[1].Weight != 1 {
		t.Fatalf("unexpected triton config: %+v", c.Backends[1])
	}
}

func TestStreamUsageDefaultsByKind(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{
		"BACKENDS":           "vllm,triton",
		"BACKEND_VLLM_URL":   "http://v:8000",
		"BACKEND_TRITON_URL": "http://t:9000",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Backends[0].StreamUsage || c.Backends[1].StreamUsage {
		t.Fatalf("defaults: vllm=%v triton=%v, want true/false", c.Backends[0].StreamUsage, c.Backends[1].StreamUsage)
	}
	c, err = LoadFrom(env(map[string]string{
		"BACKENDS": "triton", "BACKEND_TRITON_URL": "http://t:9000", "BACKEND_TRITON_STREAM_USAGE": "true",
	}))
	if err != nil || !c.Backends[0].StreamUsage {
		t.Fatalf("explicit opt-in not honoured: %+v %v", c.Backends, err)
	}
	if _, err := LoadFrom(env(map[string]string{"BACKENDS": "mock", "BACKEND_MOCK_STREAM_USAGE": "maybe"})); err == nil {
		t.Fatal("expected an error for a non-boolean STREAM_USAGE")
	}
}

func TestMockTokenDelay(t *testing.T) {
	c, err := LoadFrom(env(map[string]string{
		"BACKENDS":                        "mock-a,mock-b",
		"BACKEND_MOCK_A_KIND":             "mock",
		"BACKEND_MOCK_B_KIND":             "mock",
		"BACKEND_MOCK_B_MOCK_TOKEN_DELAY": "80ms",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Backends[0].MockTokenDelay != 20*time.Millisecond || c.Backends[1].MockTokenDelay != 80*time.Millisecond {
		t.Fatalf("delays = %v, %v", c.Backends[0].MockTokenDelay, c.Backends[1].MockTokenDelay)
	}
	z, err := LoadFrom(env(map[string]string{"BACKENDS": "mock", "BACKEND_MOCK_MOCK_TOKEN_DELAY": "0"}))
	if err != nil || z.Backends[0].MockTokenDelay != 0 {
		t.Fatalf("0 delay not honoured: %+v %v", z.Backends, err)
	}
}

func TestErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"missing url":     {"BACKENDS": "vllm"},
		"unknown kind":    {"BACKENDS": "foo"},
		"duplicate":       {"BACKENDS": "mock,mock"},
		"bad weight":      {"BACKENDS": "mock", "BACKEND_MOCK_WEIGHT": "0"},
		"bad timeout":     {"BACKENDS": "mock", "BACKEND_MOCK_TIMEOUT": "soon"},
		"bad policy":      {"ROUTING_POLICY": "random"},
		"bad retries":     {"MAX_RETRIES": "-1"},
		"bad queue":       {"MAX_QUEUE": "x"},
		"bad req timeout": {"REQUEST_TIMEOUT": "0s"},
		"bad shutdown":    {"SHUTDOWN_TIMEOUT": "x"},
		"bad mock delay":  {"BACKENDS": "mock", "BACKEND_MOCK_MOCK_TOKEN_DELAY": "-5ms"},
		"junk mock delay": {"BACKENDS": "mock", "BACKEND_MOCK_MOCK_TOKEN_DELAY": "fast"},
	}
	for name, m := range cases {
		if _, err := LoadFrom(env(m)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
