package proxy

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

const (
	healthPath        = "/healthz"
	librarySearchPath = "/api/v2/libs/search"
	contextPath       = "/api/v2/context"
	cliEventsPath     = "/api/v2/cli/events"
)

var errMissingTransport = errors.New("proxy transport is required")

type Options struct {
	UpstreamBaseURL string
	UpstreamAPIKey  string
	ProxyAPIKey     string
	Transport       http.RoundTripper
	Logger          *log.Logger
}

type Handler struct {
	accountProxy   *httputil.ReverseProxy
	anonymousProxy *httputil.ReverseProxy
	proxyAPIKey    string
	logger         *log.Logger
}

type route struct {
	method      string
	usesAccount bool
}

type errorPayload struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

type healthPayload struct {
	Status string `json:"status"`
}

type jsonResponse struct {
	status  int
	payload any
	headers http.Header
}

type reverseProxyOptions struct {
	target         *url.URL
	upstreamAPIKey string
	transport      http.RoundTripper
	pool           httputil.BufferPool
	logger         *log.Logger
}

func NewHandler(options Options) (*Handler, error) {
	if options.Transport == nil {
		return nil, errMissingTransport
	}
	if strings.TrimSpace(options.UpstreamAPIKey) == "" {
		return nil, errors.New("upstream API key is required")
	}
	target, err := url.Parse(options.UpstreamBaseURL)
	if err != nil || target.Host == "" {
		return nil, errors.New("upstream base URL is invalid")
	}
	logger := options.Logger
	if logger == nil {
		logger = log.Default()
	}
	pool := newBufferPool()

	return &Handler{
		accountProxy: newReverseProxy(reverseProxyOptions{
			target:         target,
			upstreamAPIKey: options.UpstreamAPIKey,
			transport:      options.Transport,
			pool:           pool,
			logger:         logger,
		}),
		anonymousProxy: newReverseProxy(reverseProxyOptions{
			target:    target,
			transport: options.Transport,
			pool:      pool,
			logger:    logger,
		}),
		proxyAPIKey: options.ProxyAPIKey,
		logger:      logger,
	}, nil
}

func (handler *Handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	if request.URL.Path == healthPath {
		handler.serveHealth(response, request)
		return
	}
	route, found := findRoute(request.URL.Path)
	if !found {
		handler.writeJSON(response, jsonResponse{
			status:  http.StatusNotFound,
			payload: errorPayload{Error: "route_not_found", Message: "unsupported proxy route"},
		})
		return
	}
	if request.Method != route.method {
		handler.writeJSON(response, jsonResponse{
			status:  http.StatusMethodNotAllowed,
			payload: errorPayload{Error: "method_not_allowed", Message: "unsupported method"},
			headers: http.Header{"Allow": []string{route.method}},
		})
		return
	}
	if route.usesAccount && !isAuthorized(request, handler.proxyAPIKey) {
		handler.writeJSON(response, jsonResponse{
			status:  http.StatusUnauthorized,
			payload: errorPayload{Error: "unauthorized", Message: "invalid proxy API key"},
			headers: http.Header{"WWW-Authenticate": []string{`Bearer realm="context7-proxy"`}},
		})
		return
	}
	if route.usesAccount {
		handler.accountProxy.ServeHTTP(response, request)
		return
	}
	handler.anonymousProxy.ServeHTTP(response, request)
}

func (handler *Handler) serveHealth(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		handler.writeJSON(response, jsonResponse{
			status:  http.StatusMethodNotAllowed,
			payload: errorPayload{Error: "method_not_allowed", Message: "unsupported method"},
			headers: http.Header{"Allow": []string{http.MethodGet}},
		})
		return
	}
	handler.writeJSON(response, jsonResponse{status: http.StatusOK, payload: healthPayload{Status: "ok"}})
}

func findRoute(path string) (route, bool) {
	switch path {
	case librarySearchPath, contextPath:
		return route{method: http.MethodGet, usesAccount: true}, true
	case cliEventsPath:
		return route{method: http.MethodPost, usesAccount: false}, true
	default:
		return route{}, false
	}
}

func newReverseProxy(options reverseProxyOptions) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite:      newRewrite(options.target, options.upstreamAPIKey),
		Transport:    options.transport,
		BufferPool:   options.pool,
		ErrorLog:     options.logger,
		ErrorHandler: newProxyErrorHandler(options.logger),
	}
}

func newRewrite(target *url.URL, upstreamAPIKey string) func(*httputil.ProxyRequest) {
	return func(proxyRequest *httputil.ProxyRequest) {
		proxyRequest.SetURL(target)
		proxyRequest.Out.Host = proxyRequest.Out.URL.Host
		proxyRequest.Out.Header = forwardedHeaders(proxyRequest.In.Header)
		proxyRequest.Out.Header.Set("Accept-Encoding", "identity")
		if upstreamAPIKey != "" {
			proxyRequest.Out.Header.Set("Authorization", "Bearer "+upstreamAPIKey)
		}
	}
}

func forwardedHeaders(source http.Header) http.Header {
	result := make(http.Header)
	for name, values := range source {
		if !isForwardedHeader(name) {
			continue
		}
		for _, value := range values {
			result.Add(name, value)
		}
	}
	return result
}

func isForwardedHeader(name string) bool {
	lowerName := strings.ToLower(name)
	switch lowerName {
	case "accept", "accept-language", "content-type", "traceparent", "tracestate", "user-agent", "x-request-id",
		"x-context7-source", "x-context7-client-ide", "x-context7-client-version", "x-context7-transport":
		return true
	default:
		return false
	}
}

func isAuthorized(request *http.Request, proxyAPIKey string) bool {
	if proxyAPIKey == "" {
		return true
	}
	scheme, token, found := strings.Cut(request.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	actualHash := sha256.Sum256([]byte(strings.TrimSpace(token)))
	expectedHash := sha256.Sum256([]byte(proxyAPIKey))
	return subtle.ConstantTimeCompare(actualHash[:], expectedHash[:]) == 1
}

func newProxyErrorHandler(logger *log.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(response http.ResponseWriter, _ *http.Request, proxyError error) {
		logger.Printf("Context7 upstream request failed: %v", proxyError)
		if err := writeJSON(response, jsonResponse{
			status: http.StatusBadGateway,
			payload: errorPayload{
				Error:   "upstream_request_failed",
				Message: proxyError.Error(),
			},
		}); err != nil {
			logger.Printf("failed to write proxy error response: %v", err)
		}
	}
}

func (handler *Handler) writeJSON(response http.ResponseWriter, output jsonResponse) {
	if err := writeJSON(response, output); err != nil {
		handler.logger.Printf("failed to write JSON response: %v", err)
	}
}

func writeJSON(response http.ResponseWriter, output jsonResponse) error {
	for name, values := range output.headers {
		for _, value := range values {
			response.Header().Add(name, value)
		}
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(output.status)
	return json.NewEncoder(response).Encode(output.payload)
}
