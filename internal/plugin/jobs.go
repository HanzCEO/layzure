package plugin

import (
	"context"
	"log"
	"maps"
	"time"
)

func (s *Store) Run(ctx context.Context, host func() HostContext) {
	go s.autoUpdate(ctx)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		s.runDue(ctx, host(), time.Now().UTC())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Store) autoUpdate(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		for _, entry := range s.List() {
			if ctx.Err() != nil {
				return
			}
			if entry.AutoUpdate {
				if _, err := s.Update(ctx, entry.ID, true); err != nil {
					log.Printf("plugin %s update: %v", entry.ID, err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Store) runDue(ctx context.Context, host HostContext, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, entry := range s.installed {
		for _, job := range entry.Jobs {
			key := id + "/" + job.ID
			status := entry.Scheduled[job.ID]
			if s.running[key] || status.NextRun.IsZero() || status.NextRun.After(now) {
				continue
			}
			schedule, err := parseSchedule(job.Schedule)
			if err != nil {
				continue
			}
			due := status.NextRun
			status = JobStatus{LastRun: &now, NextRun: schedule.Next(now), Result: "Running"}
			entry.Scheduled = maps.Clone(entry.Scheduled)
			entry.Scheduled[job.ID] = status
			if err := s.save(id, &entry); err != nil {
				log.Printf("plugin %s job %s: %v", id, job.ID, err)
				break
			}
			s.running[key] = true
			go s.runJob(ctx, entry, host, job, due, now)
		}
	}
}

func (s *Store) runJob(ctx context.Context, entry Installed, host HostContext, job Job, due, started time.Time) {
	_, err := s.invoke(ctx, entry, host, "job", job.ID, map[string]time.Time{"scheduledAt": due, "startedAt": started})
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.running, entry.ID+"/"+job.ID)
	current, found := s.installed[entry.ID]
	status, scheduled := current.Scheduled[job.ID]
	if !found || !scheduled || status.LastRun == nil || !status.LastRun.Equal(started) {
		return
	}
	status.Result = "Succeeded"
	if err != nil {
		status.Result = "Failed"
	}
	current.Scheduled = maps.Clone(current.Scheduled)
	current.Scheduled[job.ID] = status
	if err := s.save(entry.ID, &current); err != nil {
		log.Printf("plugin %s job %s: %v", entry.ID, job.ID, err)
	}
}
