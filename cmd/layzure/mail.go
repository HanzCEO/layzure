package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/HanzCEO/layzure/internal/assistant"
	"github.com/HanzCEO/layzure/internal/mailbox"
	"github.com/HanzCEO/layzure/internal/setup"
)

type messageRequest struct {
	Password string `json:"password"`
	Folder   string `json:"folder"`
	UID      uint32 `json:"uid"`
	Validity uint32 `json:"validity"`
}

type localMailboxKey struct{}

func localMailbox(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), localMailboxKey{}, r.Header.Get("X-Layzure-Mailbox"))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func requestMailbox(ctx context.Context, manager *setup.Manager) (host, account string, ok bool) {
	if session, ok := ctx.Value(webmailSessionKey{}).(webmailSession); ok {
		return manager.MailAccount(session.address)
	}
	address, _ := ctx.Value(localMailboxKey{}).(string)
	return manager.MailAccount(address)
}

func readMessage(ctx context.Context, manager *setup.Manager, request messageRequest, markRead bool) (mailbox.Message, error) {
	host, account, ok := requestMailbox(ctx, manager)
	if !ok {
		return mailbox.Message{}, errors.New("Choose an active mailbox before opening a message.")
	}
	return mailbox.Read(ctx, host, account, requestPassword(ctx, request.Password), request.Folder, request.Validity, request.UID, markRead)
}

func registerMailbox(mux *http.ServeMux, manager *setup.Manager) {
	mux.HandleFunc("POST /api/inbox", jsonEndpoint(func(ctx context.Context, input struct {
		Password string
		Folder   string
		Query    string
		Page     int
	}) (any, error) {
		host, account, ok := requestMailbox(ctx, manager)
		if !ok {
			return nil, errors.New("Choose an active mailbox before opening the inbox.")
		}
		return mailbox.List(ctx, host, account, requestPassword(ctx, input.Password), input.Folder, input.Query, input.Page)
	}))
	mux.HandleFunc("POST /api/message", jsonEndpoint(func(ctx context.Context, input struct {
		messageRequest
		MarkRead bool `json:"markRead"`
	}) (any, error) {
		return readMessage(ctx, manager, input.messageRequest, input.MarkRead)
	}))
	mux.HandleFunc("POST /api/send", jsonEndpoint(func(ctx context.Context, input struct {
		Password string
		mailbox.Outgoing
	}) (any, error) {
		host, account, ok := requestMailbox(ctx, manager)
		if !ok {
			return nil, errors.New("Choose an active mailbox before sending messages.")
		}
		return mailbox.Send(ctx, host, account, requestPassword(ctx, input.Password), input.Outgoing)
	}))
	mux.HandleFunc("POST /api/assistant", jsonEndpoint(func(ctx context.Context, input struct {
		messageRequest
		Task string
	}) (any, error) {
		config, err := manager.AgentConfig()
		if err != nil {
			return nil, err
		}
		message, err := readMessage(ctx, manager, input.messageRequest, false)
		if err != nil {
			return nil, err
		}
		result, err := assistant.Run(ctx, config, input.Task, message)
		return map[string]string{"text": result}, err
	}))
}

type agentSettingsView struct {
	BaseURL   string `json:"baseURL"`
	Model     string `json:"model"`
	HasAPIKey bool   `json:"hasAPIKey"`
}

func viewAgentSettings(config assistant.Config) agentSettingsView {
	return agentSettingsView{BaseURL: config.BaseURL, Model: config.Model, HasAPIKey: config.APIKey != ""}
}

func registerAgentSettings(mux *http.ServeMux, manager *setup.Manager) {
	mux.HandleFunc("GET /api/assistant/settings", func(w http.ResponseWriter, _ *http.Request) {
		config, err := manager.AgentConfig()
		if err != nil {
			respond(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		respond(w, http.StatusOK, viewAgentSettings(config))
	})
	mux.HandleFunc("POST /api/assistant/settings", jsonEndpoint(func(_ context.Context, input struct {
		BaseURL string  `json:"baseURL"`
		Model   string  `json:"model"`
		APIKey  *string `json:"apiKey"`
	}) (any, error) {
		config, err := manager.SaveAgentConfig(input.BaseURL, input.Model, input.APIKey)
		return viewAgentSettings(config), err
	}))
}
