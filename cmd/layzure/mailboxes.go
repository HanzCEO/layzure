package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/HanzCEO/layzure/internal/setup"
)

// mailboxCaller resolves the authenticated mailbox behind a request. A webmail
// session always wins, so a request cannot borrow another mailbox by setting a
// header while signed in. Only the private dashboard falls back to the selected
// local mailbox.
func mailboxCaller(ctx context.Context, manager *setup.Manager) (string, bool) {
	if session, ok := ctx.Value(webmailSessionKey{}).(webmailSession); ok {
		return session.address, true
	}
	address, _ := ctx.Value(localMailboxKey{}).(string)
	_, account, found := manager.MailAccount(address)
	return account, found
}

func registerMailboxAdmin(mux *http.ServeMux, manager *setup.Manager) {
	mux.HandleFunc("POST /api/mailboxes", jsonAction(func(ctx context.Context, input struct {
		Domain   string `json:"domain"`
		Mailbox  string `json:"mailbox"`
		Password string `json:"password"`
	}) error {
		caller, ok := mailboxCaller(ctx, manager)
		if !ok {
			return errors.New("Sign in to add a mailbox.")
		}
		return manager.CreateMailbox(caller, input.Domain, input.Mailbox, input.Password)
	}))
}
