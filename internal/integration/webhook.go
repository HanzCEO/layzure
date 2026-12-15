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

type Catalog struct {
	Available []Manifest `json:"available"`
	Invalid   []string   `json:"invalid"`
}

var (
	slug      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	tokenName = regexp.MustCompile(`^LAYZURE_INTEGRATION_[A-Z0-9_]+$`)
)

func List(directory string) (Catalog, error) {
	catalog := Catalog{Available: []Manifest{}, Invalid: []string{}}
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return catalog, nil
	}
	if err != nil {
		return catalog, errors.New("Could not read the integration directory.")
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		manifest, err := readManifest(directory, strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			catalog.Invalid = append(catalog.Invalid, entry.Name())
			continue
		}
		manifest.TokenEnv = ""
		catalog.Available = append(catalog.Available, manifest)
	}
	return catalog, nil
}

func readManifest(directory, id string) (Manifest, error) {
	var manifest Manifest
	if !slug.MatchString(id) {
		return manifest, errors.New("Invalid integration ID.")
	}
	file, err := os.Open(filepath.Join(directory, id+".json"))
	if err != nil {
		return manifest, errors.New("This integration is unavailable.")
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 8<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil || decoder.Decode(new(any)) != io.EOF ||
		manifest.Version != 1 || manifest.ID != id || strings.TrimSpace(manifest.Name) == "" ||
		(manifest.TokenEnv != "" && !tokenName.MatchString(manifest.TokenEnv)) {
		return Manifest{}, errors.New("This integration has an invalid manifest.")
	}
	endpoint, err := url.Parse(manifest.Endpoint)
	if err != nil || (endpoint.Scheme != "https" && endpoint.Scheme != "http") ||
		endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return Manifest{}, errors.New("This integration requires a valid HTTP or HTTPS endpoint without credentials, query or fragment.")
	}
	return manifest, nil
}

func Send(ctx context.Context, directory, id, expectedEndpoint string, message mailbox.Message) error {
	manifest, err := readManifest(directory, id)
	if err != nil {
		return err
	}
	if manifest.Endpoint != expectedEndpoint {
		return errors.New("The integration destination changed. Refresh the page and confirm the new destination.")
	}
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
