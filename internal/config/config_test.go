package config

import (
	"strings"
	"testing"
	"time"
)

func mapLookup(values map[string]string) LookupEnv {
	return func(key string) (string, bool) {
		value, found := values[key]
		return value, found
	}
}

func TestLoadRequiresUpstreamAPIKey(t *testing.T) {
	_, err := Load(mapLookup(nil))
	if err == nil || !strings.Contains(err.Error(), envUpstreamAPIKey) {
		t.Fatalf("expected missing key error, got %v", err)
	}
}

func TestLoadDefaults(t *testing.T) {
	settings, err := Load(mapLookup(map[string]string{envUpstreamAPIKey: "ctx7sk-test"}))
	if err != nil {
		t.Fatal(err)
	}
	if settings.Address() != "127.0.0.1:3000" {
		t.Fatalf("unexpected address %q", settings.Address())
	}
	if settings.UpstreamBaseURL != defaultUpstreamBaseURL {
		t.Fatalf("unexpected upstream URL %q", settings.UpstreamBaseURL)
	}
	if settings.MaxIdleConns != defaultMaxIdleConns {
		t.Fatalf("unexpected max idle connections %d", settings.MaxIdleConns)
	}
	if settings.MaxIdleConnsPerHost != defaultMaxIdleConnsPerHost {
		t.Fatalf("unexpected per-host idle connections %d", settings.MaxIdleConnsPerHost)
	}
	if settings.MaxConnsPerHost != defaultMaxConnsPerHost {
		t.Fatalf("unexpected max connections per host %d", settings.MaxConnsPerHost)
	}
	if settings.ServerReadHeaderTimeout != defaultReadHeaderTimeout ||
		settings.ServerReadTimeout != defaultReadTimeout ||
		settings.ServerIdleTimeout != defaultIdleTimeout {
		t.Fatal("unexpected default server timeouts")
	}
}

func TestLoadExplicitSettings(t *testing.T) {
	values := map[string]string{
		envUpstreamAPIKey:          " upstream-key ",
		envProxyAPIKey:             " proxy-key ",
		envUpstreamBaseURL:         "http://127.0.0.1:8080/context7/",
		envHost:                    "::1",
		envPort:                    "4100",
		envMaxIdleConns:            "2048",
		envMaxIdleConnsPerHost:     "512",
		envMaxConnsPerHost:         "900",
		envServerReadHeaderTimeout: "0",
		envServerReadTimeout:       "12s",
		envServerIdleTimeout:       "45s",
	}
	settings, err := Load(mapLookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if settings.Address() != "[::1]:4100" || !settings.IsLoopback() {
		t.Fatalf("unexpected listener settings: %s", settings.Address())
	}
	if settings.UpstreamBaseURL != "http://127.0.0.1:8080/context7" {
		t.Fatalf("unexpected upstream URL %q", settings.UpstreamBaseURL)
	}
	if settings.UpstreamAPIKey != "upstream-key" || settings.ProxyAPIKey != "proxy-key" {
		t.Fatal("keys were not trimmed")
	}
	if settings.ServerReadHeaderTimeout != 0 || settings.ServerReadTimeout != 12*time.Second {
		t.Fatal("read durations were not parsed")
	}
	if settings.ServerIdleTimeout != 45*time.Second {
		t.Fatal("durations were not parsed")
	}
	if settings.MaxIdleConns != 2048 || settings.MaxIdleConnsPerHost != 512 {
		t.Fatal("idle connection settings were not parsed")
	}
	if settings.MaxConnsPerHost != 900 {
		t.Fatal("connection limit was not parsed")
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	base := map[string]string{envUpstreamAPIKey: "key"}
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "port", key: envPort, value: "0"},
		{name: "negative pool", key: envMaxIdleConns, value: "-1"},
		{name: "duration", key: envServerIdleTimeout, value: "later"},
		{name: "scheme", key: envUpstreamBaseURL, value: "ftp://context7.com"},
		{name: "credentials", key: envUpstreamBaseURL, value: "https://user@context7.com"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			values := map[string]string{envUpstreamAPIKey: base[envUpstreamAPIKey], test.key: test.value}
			if _, err := Load(mapLookup(values)); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestIsLoopback(t *testing.T) {
	tests := map[string]bool{
		"127.0.0.1": true,
		"::1":       true,
		"localhost": true,
		"0.0.0.0":   false,
	}
	for host, expected := range tests {
		settings := Config{Host: host}
		if settings.IsLoopback() != expected {
			t.Fatalf("IsLoopback(%q) mismatch", host)
		}
	}
}
