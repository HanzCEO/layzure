package setup

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/emersion/go-smtp"
	"golang.org/x/net/netutil"
)

func ServeProbe(ctx context.Context, runtime string) error {
	server := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) {
		if _, err := os.Stat(filepath.Join(runtime, "probe")); err != nil {
			return nil, &smtp.SMTPError{Code: 421, EnhancedCode: smtp.EnhancedCode{4, 3, 2}, Message: "Mail setup is in progress"}
		}
		return &probeSession{runtime: runtime}, nil
	}))
	server.Domain = "setup.layzure.invalid"
	server.MaxRecipients = 1
	server.MaxMessageBytes = 256 * 1024
	server.ReadTimeout = 20 * time.Second
	server.WriteTimeout = 10 * time.Second
	server.TLSConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			certificate, err := tls.LoadX509KeyPair(filepath.Join(runtime, "fullchain.pem"), filepath.Join(runtime, "privkey.pem"))
			return &certificate, err
		},
	}
	listener, err := net.Listen("tcp", ":25")
	if err != nil {
		return err
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			if _, err := os.Stat(filepath.Join(runtime, "ready")); err == nil {
				server.Close()
				return
			}
			select {
			case <-ticker.C:
			case <-ctx.Done():
				server.Close()
				return
			}
		}
	}()
	return server.Serve(netutil.LimitListener(listener, 24))
}

type probeSession struct {
	runtime   string
	recipient string
}

func (p *probeSession) Mail(string, *smtp.MailOptions) error { return nil }
func (p *probeSession) Logout() error                        { return nil }
func (p *probeSession) Reset()                               { p.recipient = "" }

func (p *probeSession) Rcpt(recipient string, _ *smtp.RcptOptions) error {
	expected, err := os.ReadFile(filepath.Join(p.runtime, "probe"))
	if err != nil || subtle.ConstantTimeCompare([]byte(recipient), expected) != 1 {
		return &smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 3, 2}, Message: "Mail setup is in progress"}
	}
	p.recipient = recipient
	return nil
}

func (p *probeSession) Data(reader io.Reader) error {
	if p.recipient == "" {
		return errors.New("missing test recipient")
	}
	if _, err := io.Copy(io.Discard, reader); err != nil {
		return err
	}
	if err := writeFile(p.runtime, "seen", []byte(p.recipient)); err != nil {
		return &smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 3, 0}, Message: "Could not save test confirmation"}
	}
	return nil
}
