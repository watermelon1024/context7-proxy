package proxy

import "testing"

func TestNewTransportAppliesPoolSettings(t *testing.T) {
	options := TransportOptions{
		MaxIdleConns:        2048,
		MaxIdleConnsPerHost: 512,
		MaxConnsPerHost:     900,
	}
	transport := NewTransport(options)
	t.Cleanup(transport.CloseIdleConnections)

	if transport.MaxIdleConns != options.MaxIdleConns {
		t.Fatalf("unexpected MaxIdleConns %d", transport.MaxIdleConns)
	}
	if transport.MaxIdleConnsPerHost != options.MaxIdleConnsPerHost {
		t.Fatalf("unexpected MaxIdleConnsPerHost %d", transport.MaxIdleConnsPerHost)
	}
	if transport.MaxConnsPerHost != options.MaxConnsPerHost {
		t.Fatalf("unexpected MaxConnsPerHost %d", transport.MaxConnsPerHost)
	}
	if !transport.ForceAttemptHTTP2 || !transport.DisableCompression {
		t.Fatal("transport is not configured for HTTP/2 identity streaming")
	}
}
