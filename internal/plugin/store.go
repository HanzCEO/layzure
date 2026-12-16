package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type JobStatus struct {
	NextRun time.Time  `json:"nextRun"`
	LastRun *time.Time `json:"lastRun,omitempty"`
	Result  string     `json:"result,omitempty"`
}

type Installed struct {
	Manifest
	Digest      string               `json:"digest"`
	Repository  string               `json:"repository,omitempty"`
	AutoUpdate  bool                 `json:"autoUpdate"`
	UpdateError string               `json:"updateError,omitempty"`
	Scheduled   map[string]JobStatus `json:"scheduled,omitempty"`
}

type Store struct {
	dir       string
	mu        sync.Mutex
	installed map[string]Installed
	running   map[string]bool
	slots     chan struct{}
	fetch     func(context.Context, string) ([]byte, error)
}

func Open(dir string) (*Store, error) {
	store := &Store{dir: dir, installed: make(map[string]Installed), running: make(map[string]bool), slots: make(chan struct{}, 8), fetch: download}
	if err := os.MkdirAll(filepath.Join(dir, "packages"), 0700); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "registry.json"))
	if err == nil {
		if err := json.Unmarshal(data, &store.installed); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if store.installed == nil {
		store.installed = make(map[string]Installed)
	}
	if err := store.prunePackages(); err != nil {
		return nil, err
	}
	for id, entry := range store.installed {
		changed := false
		for job, status := range entry.Scheduled {
			if status.Result == "Running" {
				status.Result = "Interrupted"
				entry.Scheduled[job] = status
				changed = true
			}
		}
		if changed {
			if err := store.save(id, &entry); err != nil {
				return nil, err
			}
		}
	}
	return store, nil
}

func (s *Store) prunePackages() error {
	active := make(map[string]bool)
	for _, entry := range s.installed {
		active[filepath.Base(s.packageDir(entry))] = true
	}
	dir := filepath.Join(s.dir, "packages")
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		if !active[file.Name()] {
			if err := os.RemoveAll(filepath.Join(dir, file.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) List() []Installed {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries := make([]Installed, 0, len(s.installed))
	for _, id := range slices.Sorted(maps.Keys(s.installed)) {
		entries = append(entries, s.installed[id])
	}
	return entries
}

func (s *Store) Get(id string) (Installed, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, found := s.installed[id]
	return entry, found
}

func (s *Store) packageDir(entry Installed) string {
	return filepath.Join(s.dir, "packages", entry.ID+"-"+entry.Digest)
}

func (s *Store) BrowserEntries() []string {
	entries := []string{}
	for _, entry := range s.List() {
		if entry.Browser != "" {
			asset := (&url.URL{Path: strings.TrimPrefix(entry.Browser, "web/")}).EscapedPath()
			entries = append(entries, "/api/plugin-assets/"+entry.ID+"/"+entry.Digest+"/"+asset)
		}
	}
	return entries
}

func (s *Store) InstallRepository(ctx context.Context, raw string) (Installed, error) {
	repo, err := repository(raw)
	if err != nil {
		return Installed{}, err
	}
	data, err := s.fetch(ctx, repo)
	if err != nil {
		return Installed{}, err
	}
	return s.install(data, repo, "", "", false)
}

func (s *Store) InstallZIP(data []byte, replaceID string) (Installed, error) {
	expected, _ := s.Get(replaceID)
	return s.install(data, "", replaceID, expected.Digest, false)
}

func (s *Store) Update(ctx context.Context, id string, automatic bool) (bool, error) {
	entry, found := s.Get(id)
	if !found {
		return false, errors.New("This plugin is unavailable.")
	}
	if entry.Repository == "" {
		return false, errors.New("Upload a new ZIP to update this plugin.")
	}
	if automatic && !entry.AutoUpdate {
		return false, nil
	}
	data, err := s.fetch(ctx, entry.Repository)
	var updated Installed
	if err == nil {
		updated, err = s.install(data, entry.Repository, id, entry.Digest, automatic)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, found := s.installed[id]
	if found && current.Digest == entry.Digest && (err != nil || current.UpdateError != "") {
		current.UpdateError = ""
		if err != nil {
			current.UpdateError = err.Error()
		}
		err = errors.Join(err, s.save(id, &current))
	}
	return err == nil && updated.Digest != "" && updated.Digest != entry.Digest, err
}

func (s *Store) install(data []byte, source, replaceID, previousDigest string, automatic bool) (Installed, error) {
	stage, err := os.MkdirTemp(filepath.Join(s.dir, "packages"), ".stage-")
	if err != nil {
		return Installed{}, err
	}
	defer os.RemoveAll(stage)
	manifest, digest, err := unpack(data, stage)
	if err != nil {
		return Installed{}, err
	}
	if replaceID != "" && manifest.ID != replaceID {
		return Installed{}, errors.New("The replacement package must keep the same plugin ID.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, exists := s.installed[manifest.ID]
	if replaceID == "" && exists {
		return Installed{}, errors.New("A plugin already uses this ID. Choose Update on the installed plugin.")
	}
	if replaceID != "" && (!exists || previous.Digest != previousDigest) {
		return Installed{}, errors.New("This plugin changed during the update. Refresh and try again.")
	}
	if automatic && !previous.AutoUpdate {
		return previous, nil
	}
	if exists && digest == previous.Digest {
		return previous, nil
	}
	if exists && source == "" {
		source = previous.Repository
	}
	if source == "" && manifest.UpdateRepository != "" {
		source, _ = repository(manifest.UpdateRepository)
	}
	entry := Installed{Manifest: manifest, Digest: digest, Repository: source, AutoUpdate: previous.AutoUpdate, Scheduled: make(map[string]JobStatus)}
	oldSchedules := make(map[string]string)
	for _, job := range previous.Jobs {
		oldSchedules[job.ID] = job.Schedule
	}
	now := time.Now().UTC()
	for _, job := range entry.Jobs {
		if oldSchedules[job.ID] == job.Schedule {
			entry.Scheduled[job.ID] = previous.Scheduled[job.ID]
		} else {
			schedule, _ := parseSchedule(job.Schedule)
			entry.Scheduled[job.ID] = JobStatus{NextRun: schedule.Next(now)}
		}
	}
	destination := s.packageDir(entry)
	if _, err := os.Stat(destination); errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(stage, destination); err != nil {
			return Installed{}, err
		}
	} else if err != nil {
		return Installed{}, err
	}
	return entry, s.save(manifest.ID, &entry)
}

func (s *Store) Toggle(id string, automatic bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, found := s.installed[id]
	if !found {
		return errors.New("This plugin is unavailable.")
	}
	if automatic && entry.Repository == "" {
		return errors.New("Automatic updates need a GitHub repository.")
	}
	entry.AutoUpdate = automatic
	return s.save(id, &entry)
}

func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.installed[id]; !found {
		return errors.New("This plugin is unavailable.")
	}
	return s.save(id, nil)
}

// save commits a single registry change. The caller holds s.mu.
func (s *Store) save(id string, entry *Installed) error {
	entries := maps.Clone(s.installed)
	if entry == nil {
		delete(entries, id)
	} else {
		entries[id] = *entry
	}
	file, err := os.CreateTemp(s.dir, ".registry-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(entries)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(s.dir, "registry.json")); err != nil {
		return fmt.Errorf("could not save the plugin registry: %w", err)
	}
	s.installed = entries
	return nil
}
