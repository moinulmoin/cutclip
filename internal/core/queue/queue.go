package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/captions"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
)

// Manager runs a persisted sequential export queue with remote cooldown awareness
// while allowing local file exports to run even if remote downloads are cooling down.
type Manager struct {
	mu       sync.Mutex
	storePath string
	exporter *Exporter
	ytdlpSvc *ytdlp.Service
	cooldown *ytdlp.CooldownTracker
	logger   *logging.Logger
	onChange func([]ExportJob)

	jobs      []ExportJob
	cancels   map[string]context.CancelFunc
	stopped   bool
	wg        sync.WaitGroup
	wakeCh    chan struct{}
	stopCh    chan struct{}
}

func NewManager(
	dataDir string,
	exporter *Exporter,
	ytdlpSvc *ytdlp.Service,
	cooldown *ytdlp.CooldownTracker,
	logger *logging.Logger,
	onChange func([]ExportJob),
) *Manager {
	m := &Manager{
		storePath: filepath.Join(dataDir, "queue.json"),
		exporter:  exporter,
		ytdlpSvc:  ytdlpSvc,
		cooldown:  cooldown,
		logger:    logger,
		onChange:  onChange,
		cancels:   make(map[string]context.CancelFunc),
		wakeCh:    make(chan struct{}, 1),
		stopCh:    make(chan struct{}),
	}
	m.load()
	m.wg.Add(1)
	go m.workerLoop()
	return m
}

func (m *Manager) Stop() {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	m.stopped = true
	close(m.stopCh)
	for _, cancel := range m.cancels {
		cancel()
	}
	m.mu.Unlock()
	m.wg.Wait()
}

func (m *Manager) List() []ExportJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ExportJob, len(m.jobs))
	copy(out, m.jobs)
	return out
}

func (m *Manager) Enqueue(sourceType, sourcePath, videoID, title, outputDir string, clips []ClipSpec) []ExportJob {
	m.mu.Lock()
	now := time.Now()
	added := make([]ExportJob, 0, len(clips))
	for _, clip := range clips {
		idBytes := make([]byte, 8)
		_, _ = rand.Read(idBytes)
		job := ExportJob{
			ID:         hex.EncodeToString(idBytes),
			SourceType: sourceType,
			SourcePath: sourcePath,
			VideoID:    videoID,
			Title:      title,
			Clip:       clip,
			OutputDir:  outputDir,
			Status:     StatusQueued,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		m.jobs = append([]ExportJob{job}, m.jobs...)
		added = append(added, job)
	}
	m.saveLocked()
	snap := m.snapshotLocked()
	m.mu.Unlock()

	m.notify(snap)
	m.wake()
	return added
}

func (m *Manager) Cancel(jobID string) {
	m.mu.Lock()
	if cancel, ok := m.cancels[jobID]; ok {
		cancel()
	}
	for i := range m.jobs {
		if m.jobs[i].ID == jobID && (m.jobs[i].Status == StatusQueued || m.jobs[i].Status == StatusPaused) {
			m.jobs[i].Status = StatusCanceled
			m.jobs[i].UpdatedAt = time.Now()
		}
	}
	m.saveLocked()
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notify(snap)
}

func (m *Manager) Retry(jobID string) bool {
	m.mu.Lock()
	retried := false
	for i := range m.jobs {
		if m.jobs[i].ID == jobID && (m.jobs[i].Status == StatusFailed || m.jobs[i].Status == StatusCanceled) {
			m.jobs[i].Status = StatusQueued
			m.jobs[i].Progress = 0
			m.jobs[i].Error = ""
			m.jobs[i].OutputPath = ""
			m.jobs[i].SRTPath = ""
			m.jobs[i].UpdatedAt = time.Now()
			retried = true
			break
		}
	}
	if !retried {
		m.mu.Unlock()
		return false
	}
	m.saveLocked()
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notify(snap)
	m.wake()
	return true
}

func (m *Manager) Lookup(jobID string) (ExportJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.ID == jobID {
			return j, true
		}
	}
	return ExportJob{}, false
}

func (m *Manager) ClearCompleted() {
	m.mu.Lock()
	kept := make([]ExportJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		if j.Status == StatusQueued || j.Status == StatusPaused || j.Status == StatusDownloading || j.Status == StatusExporting {
			kept = append(kept, j)
		}
	}
	m.jobs = kept
	m.saveLocked()
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notify(snap)
}

func (m *Manager) TriggerWake() {
	m.wake()
}

func (m *Manager) wake() {
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

func (m *Manager) workerLoop() {
	defer m.wg.Done()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		job, ctx, cancel, ok := m.claimNextRunnableJob()
		if ok {
			m.runJob(job, ctx, cancel)
			continue
		}

		select {
		case <-m.stopCh:
			return
		case <-m.wakeCh:
		case <-ticker.C:
		}
	}
}

// claimNextRunnableJob atomically verifies shutdown state, transitions the job to active,
// and installs its cancel handle under the same mutex used by Cancel() and Stop().
func (m *Manager) claimNextRunnableJob() (ExportJob, context.Context, context.CancelFunc, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.stopped {
		return ExportJob{}, nil, nil, false
	}

	cooldownActive := m.cooldown != nil && m.cooldown.Status().Active

	// Process oldest queued jobs first (reverse scan since newest prepended)
	for i := len(m.jobs) - 1; i >= 0; i-- {
		j := &m.jobs[i]
		if j.Status != StatusQueued && j.Status != StatusPaused {
			continue
		}
		if j.SourceType == "remote" && cooldownActive {
			if j.Status != StatusPaused {
				j.Status = StatusPaused
				j.UpdatedAt = time.Now()
				m.saveLocked()
				go m.notify(m.snapshotLocked())
			}
			continue
		}

		ctx, cancel := context.WithCancel(context.Background())
		m.cancels[j.ID] = cancel
		if j.SourceType == "remote" {
			j.Status = StatusDownloading
			j.Progress = 2
		} else {
			j.Status = StatusExporting
			j.Progress = 5
		}
		j.Error = ""
		j.UpdatedAt = time.Now()
		m.saveLocked()
		claimed := *j
		go m.notify(m.snapshotLocked())
		return claimed, ctx, cancel, true
	}
	return ExportJob{}, nil, nil, false
}

func (m *Manager) runJob(job ExportJob, ctx context.Context, cancel context.CancelFunc) {
	defer func() {
		cancel()
		m.mu.Lock()
		delete(m.cancels, job.ID)
		m.mu.Unlock()
	}()

	localSource := job.SourcePath
	clipForExport := job.Clip
	var cleanupTempSource string
	defer func() {
		if cleanupTempSource != "" {
			_ = os.Remove(cleanupTempSource)
		}
	}()

	if job.SourceType == "remote" {
		onDownloadProgress := func(pct float64) {
			m.updateJob(job.ID, func(j *ExportJob) {
				j.Progress = pct * 0.6 // Download accounts for 0..60%
			})
		}

		// Smart section-only download: for a single short remote clip (<=180s) when no full cache exists
		// and no sibling batch jobs share the same URL, pull only the padded clip section (~10x-100x faster & less IP traffic).
		useSection := false
		if _, cached := m.ytdlpSvc.HasCachedSource(job.SourcePath, job.Clip.Quality); !cached {
			clipDur := job.Clip.EndTime - job.Clip.StartTime
			if clipDur > 0 && clipDur <= 180 && !m.hasSiblingQueuedRemoteJob(job.ID, job.SourcePath) {
				useSection = true
			}
		}

		var downloaded string
		var err error
		if useSection {
			secPath, padStart, secErr := m.ytdlpSvc.DownloadSection(ctx, job.SourcePath, job.Clip.Quality, job.Clip.StartTime, job.Clip.EndTime, onDownloadProgress)
			if secErr == nil {
				downloaded = secPath
				cleanupTempSource = secPath
				clipForExport.StartTime = job.Clip.StartTime - padStart
				if clipForExport.StartTime < 0 {
					clipForExport.StartTime = 0
				}
				clipForExport.EndTime = job.Clip.EndTime - padStart
				if len(job.Clip.CaptionCues) > 0 && padStart > 0 {
					shifted := make([]captions.Cue, len(job.Clip.CaptionCues))
					for i, c := range job.Clip.CaptionCues {
						shifted[i] = captions.Cue{
							Start: c.Start - padStart,
							End:   c.End - padStart,
							Text:  c.Text,
						}
					}
					clipForExport.CaptionCues = shifted
				}
			} else if ctx.Err() != nil {
				m.handleJobFailure(job.ID, ctx, ctx.Err())
				return
			} else if m.logger != nil {
				m.logger.Warn("queue", "section download failed (%v), falling back to full cached download", secErr)
			}
		}

		if downloaded == "" {
			downloaded, err = m.ytdlpSvc.DownloadSource(ctx, job.SourcePath, job.VideoID, job.Clip.Quality, onDownloadProgress)
			if err != nil {
				m.handleJobFailure(job.ID, ctx, err)
				return
			}
		}
		localSource = downloaded

		m.updateJob(job.ID, func(j *ExportJob) {
			j.Status = StatusExporting
			j.Progress = 60
		})
	}

	res, err := m.exporter.ExportClipWithResult(ctx, localSource, job.Title, clipForExport, job.OutputDir, func(pct float64) {
		m.updateJob(job.ID, func(j *ExportJob) {
			if j.SourceType == "remote" {
				j.Progress = 60 + pct*0.4
			} else {
				j.Progress = pct
			}
		})
	})
	if err != nil {
		m.handleJobFailure(job.ID, ctx, err)
		return
	}

	m.updateJob(job.ID, func(j *ExportJob) {
		j.Status = StatusDone
		j.Progress = 100
		j.OutputPath = res.OutputPath
		j.SRTPath = res.SRTPath
		j.Error = ""
	})
}

func (m *Manager) hasSiblingQueuedRemoteJob(excludeID, sourcePath string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.ID != excludeID && j.SourceType == "remote" && j.SourcePath == sourcePath &&
			(j.Status == StatusQueued || j.Status == StatusPaused) {
			return true
		}
	}
	return false
}

func (m *Manager) handleJobFailure(jobID string, ctx context.Context, err error) {
	if ctx.Err() != nil {
		m.updateJob(jobID, func(j *ExportJob) {
			j.Status = StatusCanceled
			j.Error = ""
		})
		return
	}
	// If remote cooldown just tripped, pause the job so it auto-resumes when cooldown ends!
	if m.cooldown != nil && m.cooldown.Status().Active {
		m.updateJob(jobID, func(j *ExportJob) {
			if j.SourceType == "remote" {
				j.Status = StatusPaused
				j.Error = err.Error()
				return
			}
			j.Status = StatusFailed
			j.Error = err.Error()
		})
		return
	}
	m.updateJob(jobID, func(j *ExportJob) {
		j.Status = StatusFailed
		j.Error = err.Error()
	})
}

func (m *Manager) updateJob(jobID string, fn func(*ExportJob)) {
	m.mu.Lock()
	for i := range m.jobs {
		if m.jobs[i].ID == jobID {
			fn(&m.jobs[i])
			m.jobs[i].UpdatedAt = time.Now()
			break
		}
	}
	m.saveLocked()
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notify(snap)
}

func (m *Manager) snapshotLocked() []ExportJob {
	out := make([]ExportJob, len(m.jobs))
	copy(out, m.jobs)
	return out
}

func (m *Manager) notify(snap []ExportJob) {
	if m.onChange != nil {
		m.onChange(snap)
	}
}

func (m *Manager) load() {
	raw, err := os.ReadFile(m.storePath)
	if err != nil {
		return
	}
	var jobs []ExportJob
	if err := json.Unmarshal(raw, &jobs); err != nil {
		return
	}
	// Any job interrupted mid-flight by a crash/quit re-queues safely
	for i := range jobs {
		if jobs[i].Status == StatusDownloading || jobs[i].Status == StatusExporting {
			jobs[i].Status = StatusQueued
			jobs[i].Progress = 0
		}
	}
	m.jobs = jobs
}

func (m *Manager) saveLocked() {
	raw, err := json.MarshalIndent(m.jobs, "", "  ")
	if err != nil {
		return
	}
	tmp := m.storePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, m.storePath)
	}
}
