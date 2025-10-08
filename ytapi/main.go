package main

import (
    "fmt"
    "log"
    "net/http"
)

func main() {
    // Initialize Redis
    initRedis()

    // Initialize job queue
    jobQueue = make(chan *ConversionJob, JobQueueCapacity)

    // Start worker pool
    for i := 0; i < WorkerPoolSize; i++ {
        go startWorker(i)
    }
    // Clean orphan partial files at startup
    cleanOrphanPartFiles()

    // Background routines
    go startHealthCheck()
    go startJobCleanup()

    // Setup HTTP routes with middleware
    mux := http.NewServeMux()
    // Compose middlewares: originGuard -> userAgentGuard -> apiKeyGuard (for mutating) -> perIPConcurrencyGuard (for extract) -> perIPRateLimit -> global rate
    mux.HandleFunc("/extract", recoverMiddleware(originGuard(userAgentGuard(apiKeyGuard(perIPConcurrencyGuard(perIPRateLimit(rateLimitMiddleware(handleExtract))))))))
    mux.HandleFunc("/status/", recoverMiddleware(originGuard(userAgentGuard(perIPRateLimit(rateLimitMiddleware(handleStatus))))))
    mux.HandleFunc("/download/", recoverMiddleware(originGuard(userAgentGuard(perIPRateLimit(rateLimitMiddleware(handleDownload))))))
    mux.HandleFunc("/health", handleHealth)
    mux.HandleFunc("/progress/", recoverMiddleware(originGuard(userAgentGuard(perIPRateLimit(rateLimitMiddleware(handleProgress))))))
    mux.HandleFunc("/ready", recoverMiddleware(handleReady))
    mux.HandleFunc("/live", recoverMiddleware(handleLive))
    mux.HandleFunc("/jobs", recoverMiddleware(handleJobsList))
    mux.HandleFunc("/jobs/by-url", recoverMiddleware(handleJobByURL))
    mux.HandleFunc("/metrics", handleMetrics)
    mux.HandleFunc("/stats", handleStats)
    mux.HandleFunc("/delete/", handleDelete)

    // Graceful shutdown setup
    setupGracefulShutdown()

    fmt.Printf("🚀 High-Traffic Server running on http://localhost:8080 with %d workers\n", WorkerPoolSize)
    fmt.Printf("📊 Rate Limit: %d req/s (burst: %d)\n", RequestsPerSecond, BurstSize)
    fmt.Printf("💾 Redis: %s\n", RedisAddr)

    log.Fatal(http.ListenAndServe(":8080", mux))
}
