package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type HostContext struct {
	Host       string `json:"host"`
	Address    string `json:"address"`
	Password   string `json:"password,omitempty"`
	StateDir   string `json:"stateDir"`
	RuntimeDir string `json:"runtimeDir"`
}

const runner = `
import { readFileSync } from 'node:fs';
import { Console } from 'node:console';
import { pathToFileURL } from 'node:url';
globalThis.console = new Console(process.stderr);
const input = JSON.parse(readFileSync(0, 'utf8'));
const plugin = await import(pathToFileURL(process.argv[1]));
const event = process.argv[2];
const handler = event === 'job' ? plugin.jobs?.[input.job] : plugin[event];
if (!handler && (event === 'job' || event === 'onMessage')) throw new Error('Missing ' + (input.job ?? event) + ' handler');
const result = await handler?.(input.value, input.host);
process.stdout.write(JSON.stringify(result ?? null));
`

const maxHookOutput = 2 << 20

type limitedOutput struct{ bytes.Buffer }

func (w *limitedOutput) Write(data []byte) (int, error) {
	if len(data) > maxHookOutput-w.Len() {
		return 0, errors.New("plugin output exceeds 2 MiB")
	}
	return w.Buffer.Write(data)
}

func (s *Store) invoke(ctx context.Context, entry Installed, host HostContext, event, job string, value any) (json.RawMessage, error) {
	if entry.Server == "" {
		return nil, errors.New("This plugin has no server entry point.")
	}
	input, err := json.Marshal(map[string]any{"host": host, "job": job, "value": value})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	dataDir := filepath.Join(s.dir, "data", entry.ID)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}
	dir := s.packageDir(entry)
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", runner, filepath.Join(dir, entry.Server), event)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LAYZURE_PLUGIN_DATA="+dataDir)
	cmd.Stdin = bytes.NewReader(input)
	cmd.WaitDelay = 2 * time.Second
	var output, diagnostics limitedOutput
	cmd.Stdout, cmd.Stderr = &output, &diagnostics
	if err := cmd.Run(); err != nil {
		log.Printf("plugin %s %s: %v\n%s", entry.ID, event, err, diagnostics.String())
		return nil, fmt.Errorf("Plugin %s failed in %s. Check the server log", entry.Name, event)
	}
	if diagnostics.Len() > 0 {
		log.Printf("plugin %s %s: %s", entry.ID, event, diagnostics.String())
	}
	if !json.Valid(output.Bytes()) {
		return nil, fmt.Errorf("Plugin %s did not return JSON", entry.Name)
	}
	return output.Bytes(), nil
}

type Request struct {
	Method  string      `json:"method"`
	Path    string      `json:"path"`
	Query   string      `json:"query"`
	Headers http.Header `json:"headers"`
	Body    string      `json:"body"`
}

type Response struct {
	Status  int         `json:"status"`
	Headers http.Header `json:"headers"`
	Body    string      `json:"body"`
}

func (s *Store) MailAction(ctx context.Context, id, digest string, host HostContext, message any) error {
	entry, found := s.Get(id)
	if !found || entry.Digest != digest || entry.MessageAction == "" {
		return errors.New("This plugin changed. Reopen the integration picker and review it again.")
	}
	_, err := s.invoke(ctx, entry, host, "onMessage", "", message)
	return err
}

func (s *Store) Middleware(next http.Handler, host func(*http.Request) HostContext) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var hooks []Installed
		for _, entry := range s.List() {
			for _, prefix := range entry.Requests {
				if r.URL.Path == prefix || strings.HasPrefix(r.URL.Path, strings.TrimSuffix(prefix, "/")+"/") {
					hooks = append(hooks, entry)
					break
				}
			}
		}
		if len(hooks) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
		if err != nil {
			http.Error(w, "The plugin request body is too large or unreadable.", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		request := Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Headers: r.Header.Clone(), Body: string(data)}
		ctx, cancel := context.WithTimeout(r.Context(), 115*time.Second)
		defer cancel()
		var response *Response
		for _, entry := range hooks {
			response, err = s.callHook(ctx, entry, host(r), "beforeRequest", request)
			if err != nil {
				hookError(w, err)
				return
			}
			if response != nil {
				break
			}
		}
		if response == nil {
			recorder := httptest.NewRecorder()
			next.ServeHTTP(recorder, r.WithContext(ctx))
			response = &Response{Status: recorder.Code, Headers: recorder.Header(), Body: recorder.Body.String()}
		}
		for i := len(hooks) - 1; i >= 0; i-- {
			result, err := s.callHook(ctx, hooks[i], host(r), "afterResponse", map[string]any{"request": request, "response": response})
			if err != nil {
				hookError(w, err)
				return
			}
			if result != nil {
				response = result
			}
		}
		for key, values := range response.Headers {
			if !strings.EqualFold(key, "Content-Length") {
				w.Header()[http.CanonicalHeaderKey(key)] = values
			}
		}
		w.WriteHeader(response.Status)
		io.WriteString(w, response.Body)
	})
}

func (s *Store) callHook(ctx context.Context, entry Installed, host HostContext, event string, input any) (*Response, error) {
	raw, err := s.invoke(ctx, entry, host, event, "", input)
	if err != nil {
		return nil, err
	}
	var response *Response
	if err := json.Unmarshal(raw, &response); err != nil || (response != nil && (response.Status < 200 || response.Status > 599)) {
		return nil, fmt.Errorf("Plugin %s returned an invalid HTTP response", entry.Name)
	}
	return response, nil
}

func hookError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (s *Store) ServeAsset(w http.ResponseWriter, r *http.Request) {
	entry, found := s.Get(r.PathValue("id"))
	name := r.PathValue("file")
	if !found || entry.Browser == "" || r.PathValue("digest") != entry.Digest || name == "." ||
		!filepath.IsLocal(name) || filepath.Clean(name) != name || strings.Contains(name, "\\") {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(filepath.Join(s.packageDir(entry), "web"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	file, err := root.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(name, ".mjs") {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
	http.ServeContent(w, r, name, info.ModTime(), file)
}
