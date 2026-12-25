package main

import (
	"context"
	"net/http"

	"github.com/HanzCEO/layzure/internal/setup"
)

func registerDomains(mux *http.ServeMux, manager *setup.Manager) {
	mux.HandleFunc("GET /api/domains", func(w http.ResponseWriter, r *http.Request) {
		caller, _ := mailboxCaller(r.Context(), manager)
		respond(w, http.StatusOK, manager.DomainsFor(caller))
	})
	mux.HandleFunc("POST /api/domains/start", jsonAction(func(_ context.Context, input struct{ Domain, Mailbox string }) error {
		return manager.StartDomain(input.Domain, input.Mailbox)
	}))
	mux.HandleFunc("POST /api/domains/discard", jsonAction(func(_ context.Context, _ struct{}) error {
		return manager.DiscardDomain()
	}))
	mux.HandleFunc("POST /api/domains/dns", jsonAction(func(ctx context.Context, input struct{ Selector string }) error {
		return manager.CheckDomainDNS(ctx, input.Selector)
	}))
	mux.HandleFunc("POST /api/domains/provision", jsonAction(func(_ context.Context, input struct{ Password string }) error {
		return manager.ProvisionDomain(input.Password)
	}))
	mux.HandleFunc("POST /api/domains/verify", jsonAction(func(ctx context.Context, input struct{ Password string }) error {
		return manager.VerifyDomain(ctx, input.Password)
	}))
}
