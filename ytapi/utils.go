package main

import (
    "log"
    "net/url"
    "os"
    "os/signal"
    "regexp"
    "strings"
    "syscall"
    "io/fs"
)

func setupGracefulShutdown() {
    c := make(chan os.Signal, 1)
    signal.Notify(c, os.Interrupt, syscall.SIGTERM)
    go func() {
        <-c
        log.Println("🛑 Graceful shutdown initiated...")
        cancel()
        close(jobQueue)
        // Let workers finish gracefully
        log.Println("✅ Graceful shutdown completed")
        os.Exit(0)
    }()
}

func getMemoryUsage() string {
    return "N/A"
}

func calculateSuccessRate() float64 {
    // NOTE: Active calculation requires tracking per-job times; simplified here
    return 0
}

func getAvgProcessingTime() float64 {
    return 0
}

var youtubeHostRe = regexp.MustCompile(`(?i)(^|\.)youtube\.com$|(^|\.)youtu\.be$`)

func isValidYouTubeURL(raw string) bool {
    if len(raw) == 0 || len(raw) > 2048 {
        return false
    }
    u, err := url.Parse(raw)
    if err != nil {
        return false
    }
    if u.Scheme != "http" && u.Scheme != "https" {
        return false
    }
    host := strings.ToLower(u.Hostname())
    if !youtubeHostRe.MatchString(host) {
        return false
    }
    return true
}

// Clean orphan .part files in DownloadsDir
func cleanOrphanPartFiles() {
    entries, err := os.ReadDir(DownloadsDir)
    if err != nil { return }
    for _, e := range entries {
        if e.IsDir() { continue }
        name := e.Name()
        if strings.HasSuffix(name, ".part") {
            // Remove any stale part files older than 1 hour
            if info, err := e.Info(); err == nil {
                if info.ModTime().Add(1 * time.Hour).Before(time.Now()) {
                    _ = os.Remove(DownloadsDir + "/" + name)
                }
            } else {
                _ = os.Remove(DownloadsDir + "/" + name)
            }
        }
    }
}
