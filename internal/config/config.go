package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHost                = "127.0.0.1"
	defaultPort                = 3000
	defaultUpstreamBaseURL     = "https://context7.com"
	defaultMaxIdleConns        = 1024
	defaultMaxIdleConnsPerHost = 256
	defaultMaxConnsPerHost     = 0
	defaultReadHeaderTimeout   = 10 * time.Second
	defaultReadTimeout         = 15 * time.Second
	defaultIdleTimeout         = 2 * time.Minute
	minimumPort                = 1
	maximumPort                = 65_535
	envUpstreamAPIKey          = "CONTEXT7_UPSTREAM_API_KEY"
	envProxyAPIKey             = "CONTEXT7_PROXY_API_KEY"
	envUpstreamBaseURL         = "CONTEXT7_UPSTREAM_BASE_URL"
	envHost                    = "HOST"
	envPort                    = "PORT"
	envMaxIdleConns            = "UPSTREAM_MAX_IDLE_CONNS"
	envMaxIdleConnsPerHost     = "UPSTREAM_MAX_IDLE_CONNS_PER_HOST"
	envMaxConnsPerHost         = "UPSTREAM_MAX_CONNS_PER_HOST"
	envServerReadHeaderTimeout = "SERVER_READ_HEADER_TIMEOUT"
	envServerReadTimeout       = "SERVER_READ_TIMEOUT"
	envServerIdleTimeout       = "SERVER_IDLE_TIMEOUT"
)

type LookupEnv func(string) (string, bool)

type Config struct {
	Host                    string
	Port                    int
	UpstreamBaseURL         string
	UpstreamAPIKey          string
	ProxyAPIKey             string
	MaxIdleConns            int
	MaxIdleConnsPerHost     int
	MaxConnsPerHost         int
	ServerReadHeaderTimeout time.Duration
	ServerReadTimeout       time.Duration
	ServerIdleTimeout       time.Duration
}

func Load(lookup LookupEnv) (Config, error) {
	upstreamAPIKey, err := requiredValue(lookup, envUpstreamAPIKey)
	if err != nil {
		return Config{}, err
	}
	upstreamBaseURL, err := parseBaseURL(valueOrDefault(lookup, envUpstreamBaseURL, defaultUpstreamBaseURL))
	if err != nil {
		return Config{}, err
	}
	port, err := parsePort(lookup)
	if err != nil {
		return Config{}, err
	}
	pool, err := loadPoolConfig(lookup)
	if err != nil {
		return Config{}, err
	}
	timeouts, err := loadTimeoutConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Host:                    valueOrDefault(lookup, envHost, defaultHost),
		Port:                    port,
		UpstreamBaseURL:         upstreamBaseURL,
		UpstreamAPIKey:          upstreamAPIKey,
		ProxyAPIKey:             optionalValue(lookup, envProxyAPIKey),
		MaxIdleConns:            pool.maxIdleConns,
		MaxIdleConnsPerHost:     pool.maxIdleConnsPerHost,
		MaxConnsPerHost:         pool.maxConnsPerHost,
		ServerReadHeaderTimeout: timeouts.readHeader,
		ServerReadTimeout:       timeouts.read,
		ServerIdleTimeout:       timeouts.idle,
	}, nil
}

func (config Config) Address() string {
	return net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
}

func (config Config) IsLoopback() bool {
	if strings.EqualFold(config.Host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(config.Host, "[]"))
	return ip != nil && ip.IsLoopback()
}

type poolConfig struct {
	maxIdleConns        int
	maxIdleConnsPerHost int
	maxConnsPerHost     int
}

func loadPoolConfig(lookup LookupEnv) (poolConfig, error) {
	maxIdle, err := parseNonNegativeInteger(lookup, envMaxIdleConns, defaultMaxIdleConns)
	if err != nil {
		return poolConfig{}, err
	}
	maxIdlePerHost, err := parseNonNegativeInteger(lookup, envMaxIdleConnsPerHost, defaultMaxIdleConnsPerHost)
	if err != nil {
		return poolConfig{}, err
	}
	maxPerHost, err := parseNonNegativeInteger(lookup, envMaxConnsPerHost, defaultMaxConnsPerHost)
	if err != nil {
		return poolConfig{}, err
	}
	return poolConfig{maxIdle, maxIdlePerHost, maxPerHost}, nil
}

type timeoutConfig struct {
	readHeader time.Duration
	read       time.Duration
	idle       time.Duration
}

func loadTimeoutConfig(lookup LookupEnv) (timeoutConfig, error) {
	readHeader, err := parseDuration(lookup, envServerReadHeaderTimeout, defaultReadHeaderTimeout)
	if err != nil {
		return timeoutConfig{}, err
	}
	read, err := parseDuration(lookup, envServerReadTimeout, defaultReadTimeout)
	if err != nil {
		return timeoutConfig{}, err
	}
	idle, err := parseDuration(lookup, envServerIdleTimeout, defaultIdleTimeout)
	if err != nil {
		return timeoutConfig{}, err
	}
	return timeoutConfig{readHeader: readHeader, read: read, idle: idle}, nil
}

func requiredValue(lookup LookupEnv, key string) (string, error) {
	value := optionalValue(lookup, key)
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return value, nil
}

func optionalValue(lookup LookupEnv, key string) string {
	value, found := lookup(key)
	if !found {
		return ""
	}
	return strings.TrimSpace(value)
}

func valueOrDefault(lookup LookupEnv, key, fallback string) string {
	value := optionalValue(lookup, key)
	if value == "" {
		return fallback
	}
	return value
}

func parsePort(lookup LookupEnv) (int, error) {
	raw := valueOrDefault(lookup, envPort, strconv.Itoa(defaultPort))
	value, err := strconv.Atoi(raw)
	if err != nil || value < minimumPort || value > maximumPort {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", envPort, minimumPort, maximumPort)
	}
	return value, nil
}

func parseNonNegativeInteger(lookup LookupEnv, key string, fallback int) (int, error) {
	raw := valueOrDefault(lookup, key, strconv.Itoa(fallback))
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return value, nil
}

func parseDuration(lookup LookupEnv, key string, fallback time.Duration) (time.Duration, error) {
	raw := valueOrDefault(lookup, key, fallback.String())
	value, err := time.ParseDuration(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%s must be a non-negative Go duration", key)
	}
	return value, nil
}

func parseBaseURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("%s must be a valid absolute URL", envUpstreamBaseURL)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("%s must use http or https", envUpstreamBaseURL)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%s cannot contain credentials, query, or fragment", envUpstreamBaseURL)
	}
	path := strings.TrimRight(parsed.EscapedPath(), "/")
	return parsed.Scheme + "://" + parsed.Host + path, nil
}
