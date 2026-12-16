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
		Config assistant.Config
		Task   string
	}) (any, error) {
		message, err := readMessage(ctx, manager, input.messageRequest, false)
		if err != nil {
			return nil, err
		}
		result, err := assistant.Run(ctx, input.Config, input.Task, message)
		return map[string]string{"text": result}, err
	}))
}
