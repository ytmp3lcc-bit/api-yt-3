package main

import "net/http"

func registerJobWaiter(jobID string) chan *ConversionJob {
    ch := make(chan *ConversionJob, 1)
    jobWaiters.Lock()
    jobWaiters.m[jobID] = append(jobWaiters.m[jobID], ch)
    jobWaiters.Unlock()
    return ch
}

func notifyJobCompletion(job *ConversionJob) {
    jobWaiters.Lock()
    waiters := jobWaiters.m[job.ID]
    delete(jobWaiters.m, job.ID)
    jobWaiters.Unlock()
    for _, ch := range waiters {
        select {
        case ch <- job:
        default:
        }
        close(ch)
    }
}

func unregisterJobWaiter(jobID string, ch chan *ConversionJob) {
    jobWaiters.Lock()
    defer jobWaiters.Unlock()
    waiters := jobWaiters.m[jobID]
    for i, c := range waiters {
        if c == ch {
            jobWaiters.m[jobID] = append(waiters[:i], waiters[i+1:]...)
            break
        }
    }
    if len(jobWaiters.m[jobID]) == 0 {
        delete(jobWaiters.m, jobID)
    }
    close(ch)
}

// SSE progress pub/sub helpers
func registerProgressWaiter(jobID string) chan string {
    ch := make(chan string, 8)
    progressWaiters.Lock()
    progressWaiters.m[jobID] = append(progressWaiters.m[jobID], ch)
    progressWaiters.Unlock()
    return ch
}

func notifyProgress(jobID string, progress string) {
    progressWaiters.Lock()
    waiters := progressWaiters.m[jobID]
    progressWaiters.Unlock()
    for _, ch := range waiters {
        select {
        case ch <- progress:
        default:
        }
    }
}

func unregisterProgressWaiter(jobID string, ch chan string) {
    progressWaiters.Lock()
    defer progressWaiters.Unlock()
    waiters := progressWaiters.m[jobID]
    for i, c := range waiters {
        if c == ch {
            progressWaiters.m[jobID] = append(waiters[:i], waiters[i+1:]...)
            break
        }
    }
    close(ch)
    if len(progressWaiters.m[jobID]) == 0 {
        delete(progressWaiters.m, jobID)
    }
}

// GET /progress/{job_id} - Server-Sent Events endpoint
func handleProgress(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    if r.Method == http.MethodOptions {
        w.WriteHeader(http.StatusOK)
        return
    }

    flusher, ok := w.(http.Flusher)
    if !ok {
        http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
        return
    }

    jobID := r.URL.Path[len("/progress/"):]
    if jobID == "" {
        http.Error(w, "Missing job ID", http.StatusBadRequest)
        return
    }

    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("Connection", "keep-alive")

    ch := registerProgressWaiter(jobID)
    defer unregisterProgressWaiter(jobID, ch)

    // Send initial state if exists
    job, _ := getJobFromRedis(jobID)
    if job == nil {
        jobStore.RLock()
        job = jobStore.jobs[jobID]
        jobStore.RUnlock()
    }
    if job != nil {
        // Always send an initial event
        initial := job.Progress
        if initial == "" {
            initial = "Analyzing"
        }
        _, _ = w.Write([]byte("data: {\"progress\": \"" + initial + "\"}\n\n"))
        flusher.Flush()
        if job.Status == StatusCompleted {
            _, _ = w.Write([]byte("data: {\"status\": \"completed\", \"download_url\": \"" + job.DownloadURL + "\"}\n\n"))
            flusher.Flush()
        }
    }

    // Stream updates
    notify := r.Context().Done()
    for {
        select {
        case <-notify:
            return
        case msg := <-ch:
            if msg == "__COMPLETE__" {
                job, _ := getJobFromRedis(jobID)
                if job == nil {
                    jobStore.RLock()
                    job = jobStore.jobs[jobID]
                    jobStore.RUnlock()
                }
                if job != nil {
                    _, _ = w.Write([]byte("data: {\"status\": \"completed\", \"download_url\": \"" + job.DownloadURL + "\"}\n\n"))
                    flusher.Flush()
                }
                return
            }
            _, _ = w.Write([]byte("data: {\"progress\": \"" + msg + "\"}\n\n"))
            flusher.Flush()
        }
    }
}
