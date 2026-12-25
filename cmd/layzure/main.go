package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/HanzCEO/layzure/internal/plugin"
	"github.com/HanzCEO/layzure/internal/setup"
)

const (
	stateDir   = "/var/lib/layzure"
	runtimeDir = "/var/lib/layzure-mail"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if len(os.Args) == 2 && os.Args[1] == "probe" {
		if err := setup.ServeProbe(ctx, runtimeDir); err != nil && !errors.Is(err, net.ErrClosed) {
			log.Fatal(err)
		}
		return
	}
	certificates := setup.NewCertificates(stateDir, runtimeDir)
	manager, err := setup.Open(stateDir, runtimeDir, certificates)
	if err != nil {
		log.Fatal(err)
	}
	go manager.Renew(ctx)
	plugins, err := plugin.Open(stateDir + "/plugins")
	if err != nil {
		log.Fatal(err)
	}
	go plugins.Run(ctx, func() plugin.HostContext { return pluginHost(ctx, manager, "") })
	externalWebmail := strings.ToLower(strings.TrimSpace(os.Getenv("LAYZURE_WEBMAIL_HOST")))
	mux := http.NewServeMux()
	registerSetup(mux, manager, externalWebmail == "")
	registerDomains(mux, manager)
	registerMailboxAdmin(mux, manager)
	registerPluginAdmin(mux, plugins)
	registerPluginUse(mux, manager, plugins)
	registerAgentSettings(mux, manager)
	mail := http.NewServeMux()
	registerMailbox(mail, manager)
	registerIntegrations(mail, manager, true)
	mux.Handle("/api/", plugins.Middleware(mail, func(r *http.Request) plugin.HostContext {
		return pluginHost(r.Context(), manager, "")
	}))
	files := http.FileServer(http.Dir("/opt/layzure/web"))
	mux.Handle("/", files)
	app := applicationServer(":8080", localOnly(localMailbox(mux)))
	challengeHandler := http.Handler(certificates)
	if externalWebmail == "" {
		challengeHandler = challengeAndRedirect(certificates, manager.ManagedWebmailHost)
	}
	challenge := &http.Server{Addr: ":8081", Handler: challengeHandler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	servers := []*http.Server{app, challenge}
	if externalWebmail != "" {
		servers = append(servers, applicationServer(":8082", webmailHandler(func() string { return externalWebmail }, manager, files, plugins)))
	} else {
		webmail := applicationServer(":8443", webmailHandler(manager.ManagedWebmailHost, manager, files, plugins))
		webmail.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				host := manager.ManagedWebmailHost()
				if host == "" || !strings.EqualFold(hello.ServerName, host) {
					return nil, errors.New("webmail is unavailable for this hostname")
				}
				return certificates.GetCertificate(host)
			},
		}
		servers = append(servers, webmail)
	}
	failures := make(chan error, len(servers))
	for _, server := range servers {
		go func() {
			if server.TLSConfig != nil {
				failures <- server.ListenAndServeTLS("", "")
				return
			}
			failures <- server.ListenAndServe()
		}()
	}
	select {
	case err := <-failures:
		log.Fatal(err)
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, server := range servers {
			server.Shutdown(shutdown)
		}
	}
}

func applicationServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 130 * time.Second}
}

func registerSetup(mux *http.ServeMux, manager *setup.Manager, managedWebmailAvailable bool) {
	mux.HandleFunc("GET /api/setup", func(w http.ResponseWriter, _ *http.Request) {
		state := manager.Status()
		view := struct {
			setup.State
			ManagedWebmailAvailable bool   `json:"managedWebmailAvailable"`
			WebmailURL              string `json:"webmailURL,omitempty"`
		}{State: state, ManagedWebmailAvailable: managedWebmailAvailable}
		if managedWebmailAvailable && state.ManagedWebmail && state.Step >= 3 {
			view.WebmailURL = "https://" + state.Host
		}
		respond(w, http.StatusOK, view)
	})
	if managedWebmailAvailable {
		mux.HandleFunc("POST /api/setup/webmail", jsonAction(func(ctx context.Context, _ struct{}) error {
			return manager.EnableManagedWebmail(ctx)
		}))
	}
	mux.HandleFunc("POST /api/setup/identity", jsonAction(func(_ context.Context, input setup.Identity) error {
		return manager.SetIdentity(input)
	}))
	mux.HandleFunc("POST /api/setup/network", jsonAction(func(ctx context.Context, input struct{ IP string }) error {
		return manager.SetNetwork(ctx, input.IP)
	}))
	mux.HandleFunc("POST /api/setup/relay", jsonAction(manager.SetRelay))
	mux.HandleFunc("POST /api/setup/direct/prepare", jsonAction(func(_ context.Context, _ struct{}) error { return manager.PrepareDirect() }))
	mux.HandleFunc("POST /api/setup/direct/check", jsonAction(func(ctx context.Context, _ struct{}) error { return manager.SetDirect(ctx) }))
	mux.HandleFunc("POST /api/setup/back", jsonAction(func(_ context.Context, _ struct{}) error { return manager.Back() }))
	mux.HandleFunc("POST /api/setup/probe", jsonAction(func(ctx context.Context, _ struct{}) error { return manager.SendProbe(ctx) }))
	mux.HandleFunc("POST /api/setup/activate", jsonAction(func(ctx context.Context, _ struct{}) error { return manager.Activate(ctx) }))
}

func jsonAction[T any](action func(context.Context, T) error) http.HandlerFunc {
	return jsonEndpoint(func(ctx context.Context, input T) (any, error) {
		return struct{}{}, action(ctx, input)
	})
}

func jsonEndpoint[T any](action func(context.Context, T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input T
		if !readJSON(w, r, &input) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 115*time.Second)
		defer cancel()
		data, err := action(ctx, input)
		if err != nil {
			respond(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		respond(w, http.StatusOK, data)
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, input any) bool {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		respond(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Send a JSON request."})
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil || decoder.Decode(new(any)) != io.EOF {
		respond(w, http.StatusBadRequest, map[string]string{"error": "The request could not be read."})
		return false
	}
	return true
}

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		if host != "localhost" && !net.ParseIP(host).IsLoopback() {
			http.Error(w, "Use localhost to open Layzure.", http.StatusForbidden)
			return
		}
		if value := r.Header.Get("Origin"); value != "" {
			origin, err := url.Parse(value)
			if err != nil || origin.Host != r.Host || origin.Scheme != "http" {
				http.Error(w, "Use the Layzure page to change settings.", http.StatusForbidden)
				return
			}
		}
		browserHeaders(w)
		next.ServeHTTP(w, r)
	})
}

func browserHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
}
