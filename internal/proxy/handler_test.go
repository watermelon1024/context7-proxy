package proxy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	testUpstreamURL = "https://context7.test/root"
	testUpstreamKey = "ctx7sk-upstream-test"
	concurrentCalls = 512
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

type capturedRequest struct {
	method  string
	url     string
	headers http.Header
	body    string
}

func newTestHandler(t *testing.T, transport http.RoundTripper, proxyAPIKey string) *Handler {
	t.Helper()
	handler, err := NewHandler(Options{
		UpstreamBaseURL: testUpstreamURL,
		UpstreamAPIKey:  testUpstreamKey,
		ProxyAPIKey:     proxyAPIKey,
		Transport:       transport,
		Logger:          log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func responseWith(status int, body string, headers http.Header) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     headers,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func captureRequest(request *http.Request) (capturedRequest, error) {
	var body []byte
	if request.Body != nil {
		var err error
		body, err = io.ReadAll(request.Body)
		if err != nil {
			return capturedRequest{}, err
		}
	}
	return capturedRequest{
		method:  request.Method,
		url:     request.URL.String(),
		headers: request.Header.Clone(),
		body:    string(body),
	}, nil
}

func TestHealthDoesNotCallUpstream(t *testing.T) {
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		t.Fatal("health request reached upstream")
		return nil, nil
	})
	handler := newTestHandler(t, transport, "proxy-key")
	request := httptest.NewRequest(http.MethodGet, healthPath, nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK || response.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("unexpected health response: %d %s", response.Code, response.Body.String())
	}
}

func TestLibraryRequestRewritesCredentialsAndPreservesQuery(t *testing.T) {
	captured := make(chan capturedRequest, 1)
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		copy, err := captureRequest(request)
		if err != nil {
			return nil, err
		}
		captured <- copy
		return responseWith(http.StatusOK, `{\"results\":[]}`, http.Header{
			"Content-Type":        []string{"application/json"},
			"RateLimit-Limit":     []string{"100"},
			"RateLimit-Remaining": []string{"42"},
		}), nil
	})
	handler := newTestHandler(t, transport, "proxy-key")
	request := httptest.NewRequest(
		http.MethodGet,
		librarySearchPath+"?libraryName=React&query=How+to+use+hooks%3F",
		nil,
	)
	request.Header.Set("Authorization", "Bearer proxy-key")
	request.Header.Set("Cookie", "must-not-leak=true")
	request.Header.Set("X-Forwarded-For", "203.0.113.10")
	request.Header.Set("X-Context7-Source", "cli")
	request.Header.Set("X-Context7-Client-Version", "1.2.3")
	request.Header.Set("X-Context7-Admin", "must-not-leak")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	upstream := <-captured
	if upstream.url != "https://context7.test/root/api/v2/libs/search?libraryName=React&query=How+to+use+hooks%3F" {
		t.Fatalf("unexpected upstream URL %q", upstream.url)
	}
	if upstream.headers.Get("Authorization") != "Bearer "+testUpstreamKey {
		t.Fatal("upstream account credential was not installed")
	}
	if upstream.headers.Get("Cookie") != "" || upstream.headers.Get("X-Forwarded-For") != "" {
		t.Fatal("unsafe client headers reached upstream")
	}
	if upstream.headers.Get("X-Context7-Admin") != "" {
		t.Fatal("unknown Context7 header reached upstream")
	}
	if upstream.headers.Get("X-Context7-Source") != "cli" {
		t.Fatal("Context7 metadata was not forwarded")
	}
	if response.Code != http.StatusOK || response.Header().Get("RateLimit-Remaining") != "42" {
		t.Fatalf("unexpected downstream response: %d %#v", response.Code, response.Header())
	}
}

func TestContextRedirectIsNotFollowedOrRewritten(t *testing.T) {
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return responseWith(http.StatusMovedPermanently, `{\"redirectUrl\":\"/new/library\"}`, http.Header{
			"Content-Type": []string{"application/json"},
		}), nil
	})
	handler := newTestHandler(t, transport, "")
	request := httptest.NewRequest(http.MethodGet, contextPath+"?libraryId=/old/library&query=test", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusMovedPermanently {
		t.Fatalf("expected 301, got %d", response.Code)
	}
	if response.Body.String() != `{\"redirectUrl\":\"/new/library\"}` {
		t.Fatalf("response body was rewritten: %s", response.Body.String())
	}
}

func TestTelemetryForwardsBodyWithoutAccountCredential(t *testing.T) {
	captured := make(chan capturedRequest, 1)
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		copy, err := captureRequest(request)
		if err != nil {
			return nil, err
		}
		captured <- copy
		return responseWith(http.StatusAccepted, `{\"accepted\":true}`, http.Header{}), nil
	})
	handler := newTestHandler(t, transport, "proxy-key")
	payload := `{\"event\":\"command\",\"data\":{\"name\":\"library\"}}`
	request := httptest.NewRequest(http.MethodPost, cliEventsPath, strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer client-key-must-not-leak")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	upstream := <-captured
	if upstream.method != http.MethodPost || upstream.body != payload {
		t.Fatalf("telemetry was changed: %#v", upstream)
	}
	if upstream.headers.Get("Authorization") != "" {
		t.Fatal("anonymous telemetry received account credentials")
	}
	if upstream.headers.Get("Content-Type") != "application/json" {
		t.Fatal("telemetry content type was not forwarded")
	}
	if response.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", response.Code)
	}
}

func TestProxyAuthenticationProtectsAccountRoutes(t *testing.T) {
	var calls atomic.Int64
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		return responseWith(http.StatusOK, `{}`, http.Header{}), nil
	})
	handler := newTestHandler(t, transport, "proxy-key")
	tests := []struct {
		name          string
		authorization string
		wantStatus    int
	}{
		{name: "missing", wantStatus: http.StatusUnauthorized},
		{name: "wrong", authorization: "Bearer wrong", wantStatus: http.StatusUnauthorized},
		{name: "valid", authorization: "Bearer proxy-key", wantStatus: http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, librarySearchPath+"?libraryName=Go", nil)
			request.Header.Set("Authorization", test.authorization)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("expected %d, got %d", test.wantStatus, response.Code)
			}
		})
	}
	if calls.Load() != 1 {
		t.Fatalf("expected one upstream call, got %d", calls.Load())
	}
}

func TestUnsupportedRouteAndMethodStopBeforeUpstream(t *testing.T) {
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		t.Fatal("invalid request reached upstream")
		return nil, nil
	})
	handler := newTestHandler(t, transport, "")

	unknown := httptest.NewRecorder()
	handler.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, "/api/v2/unknown", nil))
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", unknown.Code)
	}

	wrongMethod := httptest.NewRecorder()
	handler.ServeHTTP(wrongMethod, httptest.NewRequest(http.MethodPost, contextPath, nil))
	if wrongMethod.Code != http.StatusMethodNotAllowed || wrongMethod.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("unexpected method response: %d %#v", wrongMethod.Code, wrongMethod.Header())
	}
}

func TestUpstreamFailureIsExposedAsBadGateway(t *testing.T) {
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errors.New("test upstream unavailable")
	})
	handler := newTestHandler(t, transport, "")
	request := httptest.NewRequest(http.MethodGet, contextPath+"?libraryId=/a/b&query=test", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), "test upstream unavailable") {
		t.Fatalf("upstream error was hidden: %s", response.Body.String())
	}
}

func TestHandlerSupportsConcurrentRequests(t *testing.T) {
	var calls atomic.Int64
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		return responseWith(http.StatusOK, `{\"ok\":true}`, http.Header{}), nil
	})
	handler := newTestHandler(t, transport, "proxy-key")
	start := make(chan struct{})
	results := make(chan error, concurrentCalls)

	for index := range concurrentCalls {
		go func() {
			<-start
			request := httptest.NewRequest(
				http.MethodGet,
				fmt.Sprintf("%s?libraryName=lib-%d", librarySearchPath, index),
				nil,
			)
			request.Header.Set("Authorization", "Bearer proxy-key")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.String() != `{\"ok\":true}` {
				results <- fmt.Errorf("request %d returned %d %q", index, response.Code, response.Body.String())
				return
			}
			results <- nil
		}()
	}
	close(start)
	for range concurrentCalls {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != concurrentCalls {
		t.Fatalf("expected %d calls, got %d", concurrentCalls, calls.Load())
	}
}

func BenchmarkHandlerParallel(b *testing.B) {
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return responseWith(http.StatusOK, `{\"results\":[]}`, http.Header{}), nil
	})
	handler, err := NewHandler(Options{
		UpstreamBaseURL: testUpstreamURL,
		UpstreamAPIKey:  testUpstreamKey,
		Transport:       transport,
		Logger:          log.New(io.Discard, "", 0),
	})
	if err != nil {
		b.Fatal(err)
	}
	body := []byte(`{\"results\":[]}`)
	b.ReportAllocs()
	b.RunParallel(func(parallel *testing.PB) {
		for parallel.Next() {
			request := httptest.NewRequest(http.MethodGet, librarySearchPath+"?libraryName=Go", nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if !bytes.Equal(response.Body.Bytes(), body) {
				b.Fatalf("unexpected response %q", response.Body.Bytes())
			}
		}
	})
}
