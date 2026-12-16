package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

const MaxArchive = 25 << 20

const maxExpanded = 100 << 20

var (
	slug     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	repoPart = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)
)

type Manifest struct {
	API              int      `json:"api"`
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Version          string   `json:"version"`
	Description      string   `json:"description,omitempty"`
	UpdateRepository string   `json:"updateRepository,omitempty"`
	Browser          string   `json:"browser,omitempty"`
	Server           string   `json:"server,omitempty"`
	Requests         []string `json:"requests,omitempty"`
	MessageAction    string   `json:"messageAction,omitempty"`
	Jobs             []Job    `json:"jobs,omitempty"`
}

type Job struct {
	ID       string `json:"id"`
	Schedule string `json:"schedule"`
}

func parseSchedule(spec string) (cron.Schedule, error) {
	if len(strings.Fields(spec)) != 5 {
		return nil, errors.New("use a five-field UTC cron expression")
	}
	return cron.ParseStandard(spec)
}

func repository(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil &&
		u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.RawPath == "" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) == 2 {
			parts[1] = strings.TrimSuffix(parts[1], ".git")
			for _, part := range parts {
				if part == "." || part == ".." || !repoPart.MatchString(part) {
					return "", errors.New("Enter an HTTPS GitHub repository URL.")
				}
			}
			return "https://github.com/" + strings.Join(parts, "/"), nil
		}
	}
	return "", errors.New("Enter an HTTPS GitHub repository URL.")
}

func download(ctx context.Context, repo string) ([]byte, error) {
	client := http.Client{
		Timeout:       45 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	endpoint := "https://codeload.github.com/" + strings.TrimPrefix(repo, "https://github.com/") + "/zip/HEAD"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not download the GitHub archive: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned HTTP %d. Check that the repository is public and has a default branch", resp.StatusCode)
	}
	return ReadArchive(resp.Body)
}

func ReadArchive(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, MaxArchive+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxArchive {
		return nil, errors.New("Use a ZIP up to 25 MiB.")
	}
	return data, nil
}

func unpack(data []byte, dir string) (Manifest, string, error) {
	var manifest Manifest
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return manifest, "", errors.New("Choose a valid ZIP archive.")
	}

	// GitHub source archives wrap the repository in a single directory.
	prefix := ""
	found := false
	for _, entry := range archive.File {
		if entry.Name == "layzure.json" {
			prefix, found = "", true
			break
		}
		if strings.Count(entry.Name, "/") == 1 && path.Base(entry.Name) == "layzure.json" {
			candidate := path.Dir(entry.Name) + "/"
			if found && prefix != candidate {
				return manifest, "", errors.New("The ZIP contains multiple plugin manifests.")
			}
			prefix, found = candidate, true
		}
	}
	if !found {
		return manifest, "", errors.New("The package needs a layzure.json manifest at its root.")
	}
	if len(archive.File) > 10000 {
		return manifest, "", errors.New("The archive contains too many files.")
	}
	var expanded uint64
	seen := make(map[string]bool)
	for _, entry := range archive.File {
		if !strings.HasPrefix(entry.Name, prefix) {
			return manifest, "", errors.New("All plugin files must be inside the same archive root.")
		}
		name := strings.TrimSuffix(strings.TrimPrefix(entry.Name, prefix), "/")
		if name == "" && entry.FileInfo().IsDir() {
			continue
		}
		if name == "." || !filepath.IsLocal(name) || path.Clean(name) != name || strings.Contains(name, "\\") || seen[name] {
			return manifest, "", errors.New("The ZIP contains an invalid or repeated path.")
		}
		seen[name] = true
		target := filepath.Join(dir, name)
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0700); err != nil {
				return manifest, "", err
			}
			continue
		}
		if !entry.Mode().IsRegular() || entry.UncompressedSize64 > maxExpanded-expanded {
			return manifest, "", errors.New("Use regular files and keep expanded packages within 100 MiB.")
		}
		expanded += entry.UncompressedSize64
		if err := extract(entry, target); err != nil {
			return manifest, "", err
		}
	}
	file, err := os.Open(filepath.Join(dir, "layzure.json"))
	if err != nil {
		return manifest, "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return manifest, "", err
	}
	if info.Size() > 64<<10 {
		return manifest, "", errors.New("The plugin manifest exceeds 64 KiB.")
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil || decoder.Decode(new(any)) != io.EOF {
		return Manifest{}, "", errors.New("The plugin manifest is invalid.")
	}
	if err := validateManifest(manifest, dir); err != nil {
		return Manifest{}, "", err
	}
	hash := sha256.Sum256(data)
	return manifest, hex.EncodeToString(hash[:]), nil
}

func extract(entry *zip.File, target string) error {
	reader, err := entry.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(file, io.LimitReader(reader, int64(entry.UncompressedSize64)+1))
	if n != int64(entry.UncompressedSize64) {
		copyErr = errors.New("ZIP file size does not match its archive entry.")
	}
	return errors.Join(copyErr, file.Close())
}

func validateManifest(manifest Manifest, dir string) error {
	if manifest.API != 1 || !slug.MatchString(manifest.ID) || strings.TrimSpace(manifest.Name) == "" || strings.TrimSpace(manifest.Version) == "" {
		return errors.New("Set api to 1 and provide a lowercase plugin ID, name, and version.")
	}
	if manifest.UpdateRepository != "" {
		if _, err := repository(manifest.UpdateRepository); err != nil {
			return err
		}
	}
	if manifest.Browser == "" && manifest.Server == "" {
		return errors.New("Declare a browser or server entry point.")
	}
	if manifest.Server == "" && (len(manifest.Jobs) > 0 || len(manifest.Requests) > 0 || manifest.MessageAction != "") {
		return errors.New("Jobs, request hooks, and mail actions need a server entry point.")
	}
	if manifest.Browser != "" && !strings.HasPrefix(manifest.Browser, "web/") {
		return errors.New("The browser entry point must be inside web/.")
	}
	for _, entry := range []string{manifest.Browser, manifest.Server} {
		if entry == "" {
			continue
		}
		if !filepath.IsLocal(entry) || path.Clean(entry) != entry || filepath.Ext(entry) != ".mjs" {
			return errors.New("Entry points must be local .mjs files.")
		}
		info, err := os.Stat(filepath.Join(dir, entry))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("entry point %q is missing", entry)
		}
	}
	for _, prefix := range manifest.Requests {
		if prefix != "/api/" && (!strings.HasPrefix(prefix, "/api/") || strings.ContainsAny(prefix, "?#%\\") ||
			path.Clean(prefix) != strings.TrimSuffix(prefix, "/")) {
			return errors.New("Request hooks must use canonical /api/ path prefixes.")
		}
	}
	ids := make(map[string]bool)
	for _, job := range manifest.Jobs {
		if !slug.MatchString(job.ID) || ids[job.ID] {
			return errors.New("Scheduled jobs need unique lowercase IDs.")
		}
		ids[job.ID] = true
		if _, err := parseSchedule(job.Schedule); err != nil {
			return fmt.Errorf("job %q: %w", job.ID, err)
		}
	}
	return nil
}
