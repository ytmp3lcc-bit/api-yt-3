## API Reference for Frontend Developers

Base URL: `http://localhost:8080`

### CORS
- Allowed origins: `*`
- Methods: `GET, POST, DELETE, OPTIONS`
- Headers: `Content-Type, Authorization`

### Rate Limiting
- Applied to: `/extract`, `/status/{job_id}`, `/download/{job_id}.mp3`, `/progress/{job_id}`
- If exceeded: `429 Too Many Requests`

---

### 1) Submit Extraction Job
POST `/extract`

Request body:
```json
{ "url": "https://www.youtube.com/watch?v=VIDEO_ID", "captcha_token": "optional" }
```

Success responses:
- Immediate/fast completion:
```json
{ "job_id": "<id>", "status": "completed", "download_url": "http://.../download/<id>.mp3", "check_status_endpoint": "http://.../status/<id>" }
```
- Pending (common path):
```json
{ "job_id": "<id>", "status": "pending", "check_status_endpoint": "http://.../status/<id>" }
```

Error responses:
- 400 Invalid JSON or missing URL
- 405 Invalid method
- 503 Queue full: `"Server busy, please try again later."`

Notes:
- For low latency UX, open `/progress/{job_id}` SSE immediately after submit to get millisecond-level stage events.

---

### 2) Check Job Status
GET `/status/{job_id}`

Response:
```json
{
  "job_id": "<id>",
  "status": "pending|processing|completed|failed",
  "progress": "Analyzing|Processing|Converting|Preparing|Ready",
  "download_url": "http://.../download/<id>.mp3",
  "error": "",
  "metadata": { "title": "", "uploader": "", "duration": 0, "audio_url": "", "ext": "mp3", "abr": 128 },
  "created_at": "",
  "completed_at": ""
}
```

Errors:
- 404 if job not found

---

### 3) Stream Progress (Server-Sent Events)
GET `/progress/{job_id}`

Headers:
- Response `Content-Type: text/event-stream`

Event format:
```
data: {"progress": "Analyzing"}

data: {"progress": "Processing"}

data: {"progress": "Converting"}

data: {"progress": "Preparing"}

data: {"progress": "Ready"}
```

Client example (browser):
```js
const es = new EventSource(`http://localhost:8080/progress/${jobId}`);
es.onmessage = (e) => {
  const payload = JSON.parse(e.data);
  // payload.progress => stage string
};
es.onerror = () => es.close();
```

Errors:
- 400 Missing job ID
- 429 Rate limit exceeded
- 500 Streaming unsupported (rare)

---

### 4) Download MP3
GET `/download/{job_id}.mp3`

Headers:
- `Content-Type: audio/mpeg`
- `Content-Disposition: attachment; filename="{job_id}.mp3"`

Errors:
- 404 File not found or conversion not completed
- 500 File path issues

Lifecycle:
- First successful download schedules file deletion in 10 minutes and cleans up memory.

---

### 5) Health
GET `/health`

```json
{ "status": "healthy|overloaded", "active_jobs": 0, "queued_jobs": 0, "completed_jobs": 0, "failed_jobs": 0, "workers": 0, "uptime": "", "memory_usage": "" }
```

### 6) Metrics
GET `/metrics`

```json
{ "active_jobs": 0, "queued_jobs": 0, "completed_jobs": 0, "failed_jobs": 0, "workers": 0, "queue_capacity": 0, "rate_limit": 0, "uptime_seconds": 0 }
```

### 7) Stats
GET `/stats`

```json
{ "total_jobs": 0, "active_jobs": 0, "queued_jobs": 0, "completed_jobs": 0, "failed_jobs": 0, "success_rate": 0, "avg_processing_time": 0 }
```

### 8) Delete Job
DELETE `/delete/{job_id}`

```json
{ "deleted": "<job_id>" }
```

Errors:
- 404 Not found
- 405 Invalid method

---

## Error Handling Contract
- **429**: backoff and retry with jitter.
- **503** on `/extract`: show a friendly "Server busy" and allow resubmit.
- **404** on `/status` or `/download`: show "Not found or not ready" and keep polling/progress listening.
- **CORS/OPTIONS**: always send `OPTIONS` preflight on browsers.

## Recommended Frontend Flow
1. POST `/extract` with URL.
2. If `status !== 'completed'`, immediately open `EventSource(/progress/{job_id})`.
3. Poll `/status/{job_id}` every 2-3s for robust state and metadata.
4. When `progress === 'Ready'` or `status === 'completed'`, enable Download: GET `/download/{job_id}.mp3`.
5. Optionally call `DELETE /delete/{job_id}` when done.

## Type Hints
`JobStatus = 'pending' | 'processing' | 'completed' | 'failed'`
`Progress = 'Analyzing' | 'Processing' | 'Converting' | 'Preparing' | 'Ready'`


