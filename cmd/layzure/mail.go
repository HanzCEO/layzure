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

func readMessage(ctx context.Context, manager *setup.Manager, request messageRequest, markRead bool) (mailbox.Message, error) {
	state := manager.Status()
	if state.Step != 4 {
		return mailbox.Message{}, errors.New("Finish mail setup before opening a message.")
	}
	return mailbox.Read(ctx, state.Host, state.Address, requestPassword(ctx, request.Password), request.Folder, request.Validity, request.UID, markRead)
}

func registerMailbox(mux *http.ServeMux, manager *setup.Manager) {
	mux.HandleFunc("POST /api/inbox", jsonEndpoint(func(ctx context.Context, input struct {
		Password string
		Folder   string
		Query    string
		Page     int
	}) (any, error) {
		state := manager.Status()
		if state.Step != 4 {
			return nil, errors.New("Finish mail setup before opening the inbox.")
		}
		return mailbox.List(ctx, state.Host, state.Address, requestPassword(ctx, input.Password), input.Folder, input.Query, input.Page)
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
		state := manager.Status()
		if state.Step != 4 {
			return nil, errors.New("Finish mail setup before sending messages.")
		}
		return mailbox.Send(ctx, state.Host, state.Address, requestPassword(ctx, input.Password), input.Outgoing)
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
