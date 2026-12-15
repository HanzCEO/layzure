package mailbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Outgoing struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

func Send(ctx context.Context, host, from, password string, input Outgoing) error {
	if password == "" || len(password) > 72 {
		return errors.New("Enter your mailbox password.")
	}
	to, err := mail.ParseAddress(input.To)
	if err != nil || !strings.Contains(to.Address, "@") || strings.ContainsAny(to.Address, "\r\n") {
		return errors.New("Enter one valid recipient address.")
	}
	subject := strings.TrimSpace(input.Subject)
	if subject == "" || len(subject) > 240 || strings.ContainsAny(subject, "\r\n") {
		return errors.New("Enter a subject on one line, up to 240 bytes.")
	}
	if strings.TrimSpace(input.Text) == "" || len(input.Text) > 48<<10 {
		return errors.New("Enter a message shorter than 48 KB.")
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: <%s>\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
		from, to.Address, mime.QEncoding.Encode("UTF-8", subject), time.Now().Format(time.RFC1123Z), hex.EncodeToString(id), host)
	writer := quotedprintable.NewWriter(&message)
	writer.Write([]byte(input.Text))
	writer.Close()

	connection, err := (&net.Dialer{Timeout: 6 * time.Second}).DialContext(ctx, "tcp", "mail:587")
	if err != nil {
		return errors.New("The mail submission service is unavailable.")
	}
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(20 * time.Second))
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return errors.New("The mail submission service is unavailable.")
	}
	defer client.Close()
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return errors.New("Could not establish a trusted connection to your sending service. Check your mail certificate.")
	}
	if err := client.Auth(smtp.PlainAuth("", from, password, host)); err != nil {
		return errors.New("Could not sign in to send mail. Check your mailbox password.")
	}
	if err := client.Mail(from); err != nil {
		return errors.New("Your sending service did not accept the mailbox address.")
	}
	if err := client.Rcpt(to.Address); err != nil {
		return errors.New("Your sending service did not accept this recipient.")
	}
	data, err := client.Data()
	if err != nil {
		return errors.New("Your sending service could not queue this message.")
	}
	if _, err := io.Copy(data, &message); err != nil {
		return errors.New("The sending connection was interrupted. Check your mail logs before retrying.")
	}
	if err := data.Close(); err != nil {
		return errors.New("The sending service did not confirm that the message was queued. Check your mail logs before retrying.")
	}
	return nil
}
