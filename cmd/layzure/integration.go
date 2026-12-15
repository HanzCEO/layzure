package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/HanzCEO/layzure/internal/integration"
	"github.com/HanzCEO/layzure/internal/setup"
)

func registerIntegrations(mux *http.ServeMux, manager *setup.Manager) {
	mux.HandleFunc("GET /api/integrations", func(w http.ResponseWriter, _ *http.Request) {
		if manager.Status().Step != 4 {
			respond(w, http.StatusForbidden, map[string]string{"error": "Finish mail setup before opening integrations."})
			return
		}
		catalog, err := integration.List(integration.ManifestDir)
		if err != nil {
			respond(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		respond(w, http.StatusOK, catalog)
	})
	mux.HandleFunc("POST /api/integrations/send", jsonAction(func(ctx context.Context, input struct {
		messageRequest
		ID       string
		Endpoint string
	}) error {
		if input.Endpoint == "" {
			return errors.New("Choose an integration and review its destination first.")
		}
		message, err := readMessage(ctx, manager, input.messageRequest)
		if err != nil {
			return err
		}
		return integration.Send(ctx, integration.ManifestDir, input.ID, input.Endpoint, message)
	}))
}
