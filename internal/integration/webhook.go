package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/HanzCEO/layzure/internal/mailbox"
)

const ManifestDir = "/opt/layzure/integrations"

type Manifest struct {
	Version     int    `json:"version"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Endpoint    string `json:"endpoint"`
	TokenEnv    string `json:"tokenEnv,omitempty"`
}

type Plugin struct {
	Manifest
	Imported bool `json:"imported"`
}

type Catalog struct {
	Available []Plugin `json:"available"`
	Invalid   []string `json:"invalid"`
}

type Store struct {
	Mounted  string
	Imported string
}

const manifestLimit = 8 << 10

var (
	slug      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	tokenName = regexp.MustCompile(`^LAYZURE_INTEGRATION_[A-Z0-9_]+$`)
)

func (s Store) List() (Catalog, error) {
	catalog := Catalog{Available: []Plugin{}, Invalid: []string{}}
	claimed := make(map[string]bool)
	for _, directory := range []string{s.Mounted, s.Imported} {
		entries, err := os.ReadDir(directory)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return catalog, errors.New("Could not read the plugin directory.")
		}
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), ".json")
			if claimed[id] {
				continue
			}
			claimed[id] = true
			if !entry.Type().IsRegular() {
				catalog.Invalid = append(catalog.Invalid, entry.Name())
				continue
			}
			manifest, err := readManifest(directory, id)
			if err != nil {
				catalog.Invalid = append(catalog.Invalid, entry.Name())
				continue
			}
			manifest.TokenEnv = ""
			catalog.Available = append(catalog.Available, Plugin{Manifest: manifest, Imported: directory == s.Imported})
		}
	}
	return catalog, nil
}

func readManifest(directory, id string) (Manifest, error) {
	var manifest Manifest
	if !slug.MatchString(id) {
		return manifest, errors.New("Invalid integration ID.")
	}
	path := filepath.Join(directory, id+".json")
	info, err := os.Lstat(path)
	if err != nil {
		return manifest, err
	}
	if !info.Mode().IsRegular() || info.Size() > manifestLimit {
		return manifest, errors.New("Use a JSON file of at most 8 KB.")
	}
	file, err := os.Open(path)
	if err != nil {
		return manifest, err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, manifestLimit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil || decoder.Decode(new(any)) != io.EOF || manifest.ID != id {
		return Manifest{}, errors.New("The integration manifest or filename is invalid.")
	}
	return manifest, validate(manifest)
}

func validate(manifest Manifest) error {
	if manifest.Version != 1 || !slug.MatchString(manifest.ID) || strings.TrimSpace(manifest.Name) == "" ||
		(manifest.TokenEnv != "" && !tokenName.MatchString(manifest.TokenEnv)) {
		return errors.New("Use a version 1 manifest with a lowercase ID and a name. Token variable names must start with LAYZURE_INTEGRATION_.")
	}
	endpoint, err := url.Parse(manifest.Endpoint)
	if err != nil || (endpoint.Scheme != "https" && endpoint.Scheme != "http") ||
		endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return errors.New("Enter an HTTP or HTTPS endpoint without credentials, a query, or a fragment.")
	}
	return nil
}

func (s Store) Install(manifest Manifest) error {
	if err := validate(manifest); err != nil {
		return err
	}
	name := manifest.ID + ".json"
	if _, err := os.Lstat(filepath.Join(s.Mounted, name)); err == nil {
		return errors.New("A server-managed integration already uses this ID.")
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("Could not check the server-managed integrations.")
	}
	data, err := json.Marshal(manifest)
	if err != nil || len(data) > manifestLimit {
		return errors.New("Use a JSON file of at most 8 KB.")
	}
	if err := os.MkdirAll(s.Imported, 0700); err != nil {
		return errors.New("Could not open the imported plugins directory.")
	}
	file, err := os.CreateTemp(s.Imported, ".import-*")
	if err != nil {
		return errors.New("Could not save this integration.")
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.New("Could not save this integration.")
	}
	if err := os.Link(file.Name(), filepath.Join(s.Imported, name)); errors.Is(err, os.ErrExist) {
		return errors.New("An imported integration already uses this ID. Remove it before importing a replacement.")
	} else if err != nil {
		return errors.New("Could not save this integration.")
	}
	return nil
}

func (s Store) Remove(id string) error {
	if !slug.MatchString(id) {
		return errors.New("Invalid integration ID.")
	}
	if err := os.Remove(filepath.Join(s.Imported, id+".json")); errors.Is(err, os.ErrNotExist) {
		return errors.New("This integration was not imported through the dashboard.")
	} else if err != nil {
		return errors.New("Could not remove this integration.")
	}
	return nil
}

func (s Store) Send(ctx context.Context, id, expectedEndpoint string, message mailbox.Message) error {
	manifest, err := readManifest(s.Mounted, id)
	if errors.Is(err, os.ErrNotExist) {
		manifest, err = readManifest(s.Imported, id)
	}
	if err != nil {
		return errors.New("This integration is unavailable. Check it in Plugins.")
	}
	if manifest.Endpoint != expectedEndpoint {
		return errors.New("The integration destination changed. Refresh the page and confirm the new destination.")
	}
	message.HTML, message.HTMLTruncated = "", false
	body, err := json.Marshal(struct {
		Version int             `json:"version"`
		Event   string          `json:"event"`
		Message mailbox.Message `json:"message"`
	}{Version: 1, Event: "message.exported", Message: message})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, manifest.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("Could not prepare the integration request.")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Layzure/1")
	if manifest.TokenEnv != "" {
		token := os.Getenv(manifest.TokenEnv)
		if token == "" {
			return errors.New("This integration is missing its authentication token.")
		}
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return errors.New("Could not reach the integration. Check that its endpoint is running.")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("The integration returned HTTP %d. Check its endpoint logs.", response.StatusCode)
	}
	return nil
}
