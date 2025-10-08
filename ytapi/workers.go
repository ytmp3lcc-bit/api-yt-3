package main

import (
    "fmt"
    "log"
    "os"
    "path/filepath"
    "sync/atomic"
    "time"
)

func startWorker(workerID int) {
    fmt.Printf("Worker %d started.\n", workerID)
    for job := range jobQueue {
        processJob(job, workerID)
    }
}

func processJob(job *ConversionJob, workerID int) {
    atomic.AddInt64(&activeJobs, 1)
    atomic.AddInt64(&queuedJobs, -1)

    log.Printf("Worker %d: Processing job %s for URL: %s\n", workerID, job.ID, job.URL)

    job.Progress = "Analyzing"
    updateJobStatus(job, StatusProcessing, "")
    notifyProgress(job.ID, job.Progress)
    job.StartedAt = time.Now()

    outputDir := DownloadsDir
    if err := os.MkdirAll(outputDir, os.ModePerm); err != nil {
        updateJobStatus(job, StatusFailed, fmt.Sprintf("Error creating downloads directory: %v", err))
        notifyJobCompletion(job)
        atomic.AddInt64(&activeJobs, -1)
        atomic.AddInt64(&failedJobs, 1)
        return
    }
    finalPath := filepath.Join(outputDir, job.ID+".mp3")
    tmpPath := finalPath + ".part"

    job.Progress = "Processing"
    notifyProgress(job.ID, job.Progress)
    audioURL, meta, err := getAudioStreamFromYTDLP(job.URL)
    if err != nil {
        handleJobFailure(job, err, "yt-dlp stream extraction failed")
        atomic.AddInt64(&activeJobs, -1)
        atomic.AddInt64(&failedJobs, 1)
        return
    }

    job.Progress = "Converting"
    notifyProgress(job.ID, job.Progress)
    // Enforce global ffmpeg concurrency
    ffmpegSem <- struct{}{}
    if err := convertStreamToMP3(audioURL, tmpPath); err != nil {
        <-ffmpegSem
        handleJobFailure(job, err, "ffmpeg conversion failed")
        atomic.AddInt64(&activeJobs, -1)
        atomic.AddInt64(&failedJobs, 1)
        _ = os.Remove(tmpPath)
        return
    }
    <-ffmpegSem
    if err := os.Rename(tmpPath, finalPath); err != nil {
        handleJobFailure(job, err, "atomic rename failed")
        atomic.AddInt64(&activeJobs, -1)
        atomic.AddInt64(&failedJobs, 1)
        _ = os.Remove(tmpPath)
        return
    }

    job.Progress = "Preparing"
    updateJobStatus(job, StatusProcessing, "")
    notifyProgress(job.ID, job.Progress)
    job.Status = StatusCompleted
    job.CompletedAt = time.Now()
    job.FilePath = finalPath
    job.DownloadURL = fmt.Sprintf("http://localhost:8080/download/%s.mp3", job.ID)
    job.Metadata = meta
    job.Error = ""

    saveJobToRedis(job)

    atomic.AddInt64(&activeJobs, -1)
    atomic.AddInt64(&completedJobs, 1)

    job.Progress = "Ready"
    saveJobToRedis(job)
    notifyProgress(job.ID, job.Progress)
    notifyProgress(job.ID, "__COMPLETE__")
    notifyJobCompletion(job)
    log.Printf("Worker %d: Job %s completed successfully. Download: %s\n", workerID, job.ID, job.DownloadURL)
}
