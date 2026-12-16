package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

	"github.com/HanzCEO/layzure/internal/integration"
	"github.com/HanzCEO/layzure/internal/setup"
)

func registerIntegrations(mux *http.ServeMux, manager *setup.Manager) {
	store := integration.Store{Mounted: integration.ManifestDir, Imported: filepath.Join(stateDir, "integrations")}
	requireSetup := func() error {
		if manager.Status().Step != 4 {
			return errors.New("Finish mail setup before opening Plugins.")
		}
		return nil
	}
	mux.HandleFunc("GET /api/integrations", func(w http.ResponseWriter, _ *http.Request) {
		if err := requireSetup(); err != nil {
			respond(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		catalog, err := store.List()
		if err != nil {
			respond(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		respond(w, http.StatusOK, catalog)
	})
	mux.HandleFunc("POST /api/integrations/install", jsonAction(func(_ context.Context, input integration.Manifest) error {
		if err := requireSetup(); err != nil {
			return err
		}
		return store.Install(input)
	}))
	mux.HandleFunc("POST /api/integrations/remove", jsonAction(func(_ context.Context, input struct{ ID string }) error {
		if err := requireSetup(); err != nil {
			return err
		}
		return store.Remove(input.ID)
	}))
	mux.HandleFunc("POST /api/integrations/send", jsonAction(func(ctx context.Context, input struct {
		messageRequest
		ID       string
		Endpoint string
	}) error {
		if input.Endpoint == "" {
			return errors.New("Choose an integration and review its destination first.")
		}
		message, err := readMessage(ctx, manager, input.messageRequest, false)
		if err != nil {
			return err
		}
		return store.Send(ctx, input.ID, input.Endpoint, message)
	}))
}
