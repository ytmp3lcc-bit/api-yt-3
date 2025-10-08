package main

import (
    "net"
    "net/http"
    "sync"
    "time"
    "os"
    "strings"
)

func rateLimitMiddleware(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if !rateLimiter.Allow() {
            http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
            return
        }
        next(w, r)
    }
}

func recoverMiddleware(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        defer func() {
            if rec := recover(); rec != nil {
                w.Header().Set("Content-Type", "application/json")
                w.WriteHeader(http.StatusInternalServerError)
                _, _ = w.Write([]byte(`{"error":"internal_server_error"}`))
            }
        }()
        next(w, r)
    }
}

func enableCORS(w http.ResponseWriter) {
    // Strict allowlist if ORIGIN_ALLOWLIST set, else *
    allowlist := getenvDefault("ORIGIN_ALLOWLIST", "*")
    if allowlist == "*" {
        w.Header().Set("Access-Control-Allow-Origin", "*")
    } else {
        // The actual Origin validation is done per request in originGuard
        // Here we omit wildcard and let originGuard set the header
    }
    w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
    w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}

func originGuard(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        allowlist := getenvDefault("ORIGIN_ALLOWLIST", "*")
        if allowlist == "*" {
            next(w, r)
            return
        }
        origin := r.Header.Get("Origin")
        if origin == "" {
            http.Error(w, "Origin required", http.StatusForbidden)
            return
        }
        for _, o := range splitCSV(allowlist) {
            if origin == o {
                w.Header().Set("Access-Control-Allow-Origin", origin)
                next(w, r)
                return
            }
        }
        http.Error(w, "Origin not allowed", http.StatusForbidden)
    }
}

func apiKeyGuard(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        expected := getenvDefault("API_KEY", APIKey)
        if expected == "" { // disabled
            next(w, r)
            return
        }
        got := r.Header.Get("Authorization")
        if got == "" {
            http.Error(w, "Missing API key", http.StatusUnauthorized)
            return
        }
        // Accept forms: "Bearer <key>" or raw key
        if strings.HasPrefix(got, "Bearer ") {
            got = strings.TrimPrefix(got, "Bearer ")
        }
        if got != expected {
            http.Error(w, "Invalid API key", http.StatusUnauthorized)
            return
        }
        next(w, r)
    }
}

func userAgentGuard(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        ua := r.Header.Get("User-Agent")
        if ua == "" || strings.Contains(strings.ToLower(ua), "bot") || strings.Contains(strings.ToLower(ua), "crawler") {
            http.Error(w, "Blocked user agent", http.StatusForbidden)
            return
        }
        next(w, r)
    }
}

// Simple per-IP concurrency guard
var (
    ipConcurrentMu sync.Mutex
    ipConcurrent   = make(map[string]int)
    ffmpegSem      = make(chan struct{}, MaxFFmpegConcurrent)
)

func perIPConcurrencyGuard(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        ip := getClientIP(r)
        ipConcurrentMu.Lock()
        if ipConcurrent[ip] >= MaxJobsPerIP {
            ipConcurrentMu.Unlock()
            http.Error(w, "Too many concurrent jobs for this IP", http.StatusTooManyRequests)
            return
        }
        ipConcurrent[ip]++
        ipConcurrentMu.Unlock()
        defer func() {
            ipConcurrentMu.Lock(); ipConcurrent[ip]--; if ipConcurrent[ip] <= 0 { delete(ipConcurrent, ip) }; ipConcurrentMu.Unlock()
        }()
        next(w, r)
    }
}

// Utility env/csv helpers
func getenvDefault(k, def string) string {
    if v := os.Getenv(k); v != "" { return v }
    return def
}

func splitCSV(s string) []string {
    parts := strings.Split(s, ",")
    out := make([]string, 0, len(parts))
    for _, p := range parts { p = strings.TrimSpace(p); if p != "" { out = append(out, p) } }
    return out
}

var (
    ipLimitersMu sync.Mutex
    ipLimiters   = make(map[string]*ipLimiter)
)

type ipLimiter struct {
    tokens       int
    lastRefill   time.Time
}

func getClientIP(r *http.Request) string {
    // Basic IP extraction; can be extended with X-Forwarded-For
    host, _, err := net.SplitHostPort(r.RemoteAddr)
    if err != nil {
        return r.RemoteAddr
    }
    return host
}

func perIPRateLimit(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        ip := getClientIP(r)
        now := time.Now()
        ipLimitersMu.Lock()
        lim, ok := ipLimiters[ip]
        if !ok {
            lim = &ipLimiter{tokens: IPBurstSize, lastRefill: now}
            ipLimiters[ip] = lim
        }
        // Refill tokens
        elapsed := now.Sub(lim.lastRefill).Seconds()
        refill := int(elapsed * float64(IPRequestsPerSecond))
        if refill > 0 {
            lim.tokens += refill
            if lim.tokens > IPBurstSize {
                lim.tokens = IPBurstSize
            }
            lim.lastRefill = now
        }
        if lim.tokens <= 0 {
            ipLimitersMu.Unlock()
            http.Error(w, "Per-IP rate limit exceeded", http.StatusTooManyRequests)
            return
        }
        lim.tokens--
        ipLimitersMu.Unlock()
        next(w, r)
    }
}
