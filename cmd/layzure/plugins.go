package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/HanzCEO/layzure/internal/plugin"
	"github.com/HanzCEO/layzure/internal/setup"
)

func pluginHost(ctx context.Context, manager *setup.Manager, password string) plugin.HostContext {
	host, address, _ := requestMailbox(ctx, manager)
	return plugin.HostContext{Host: host, Address: address, Password: requestPassword(ctx, password), StateDir: stateDir, RuntimeDir: runtimeDir}
}

func registerPluginAdmin(mux *http.ServeMux, store *plugin.Store) {
	mux.HandleFunc("GET /api/plugins", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, http.StatusOK, store.List())
	})
	mux.HandleFunc("POST /api/plugins/repository", jsonEndpoint(func(ctx context.Context, input struct{ URL string }) (any, error) {
		return store.InstallRepository(ctx, input.URL)
	}))
	mux.HandleFunc("POST /api/plugins/zip", uploadPlugin(store))
	mux.HandleFunc("POST /api/plugins/{id}/zip", uploadPlugin(store))
	mux.HandleFunc("POST /api/plugins/update", jsonEndpoint(func(ctx context.Context, input struct{ ID string }) (any, error) {
		before, _ := store.Get(input.ID)
		updated, err := store.Update(ctx, input.ID, false)
		after, _ := store.Get(input.ID)
		return map[string]bool{"updated": updated, "browserChanged": updated && (before.Browser != "" || after.Browser != "")}, err
	}))
	mux.HandleFunc("POST /api/plugins/automatic", jsonAction(func(_ context.Context, input struct {
		ID      string
		Enabled bool
	}) error {
		return store.Toggle(input.ID, input.Enabled)
	}))
	mux.HandleFunc("POST /api/plugins/remove", jsonAction(func(_ context.Context, input struct{ ID string }) error {
		return store.Remove(input.ID)
	}))
}

func uploadPlugin(store *plugin.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/zip" {
			respond(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Upload an application/zip file."})
			return
		}
		data, err := plugin.ReadArchive(r.Body)
		if err == nil {
			var entry plugin.Installed
			entry, err = store.InstallZIP(data, r.PathValue("id"))
			if err == nil {
				respond(w, http.StatusOK, entry)
				return
			}
		}
		respond(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	}
}

func registerPluginUse(mux *http.ServeMux, manager *setup.Manager, store *plugin.Store) {
	mux.HandleFunc("GET /api/plugin-assets/{id}/{digest}/{file...}", store.ServeAsset)
	mux.HandleFunc("GET /api/plugin-entrypoints", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, http.StatusOK, store.BrowserEntries())
	})
	mux.HandleFunc("GET /api/plugin-actions", func(w http.ResponseWriter, _ *http.Request) {
		type action struct {
			ID     string `json:"id"`
			Digest string `json:"digest"`
			Name   string `json:"name"`
			Label  string `json:"label"`
		}
		actions := []action{}
		for _, entry := range store.List() {
			if entry.MessageAction != "" {
				actions = append(actions, action{entry.ID, entry.Digest, entry.Name, entry.MessageAction})
			}
		}
		respond(w, http.StatusOK, actions)
	})
	mux.HandleFunc("POST /api/plugin-actions", jsonAction(func(ctx context.Context, input struct {
		messageRequest
		ID     string
		Digest string
	}) error {
		entry, ok := store.Get(input.ID)
		if !ok || input.Digest != entry.Digest || entry.MessageAction == "" {
			return errors.New("This plugin changed. Reopen the integration picker and review it again.")
		}
		message, err := readMessage(ctx, manager, input.messageRequest, false)
		if err != nil {
			return err
		}
		return store.MailAction(ctx, input.ID, input.Digest, pluginHost(ctx, manager, input.Password), message)
	}))
}
