package mailbox

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	_ "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
	"golang.org/x/net/html"
)

type Summary struct {
	UID     uint32    `json:"uid"`
	Subject string    `json:"subject"`
	From    string    `json:"from"`
	Date    time.Time `json:"date"`
	Unread  bool      `json:"unread"`
}

type Message struct {
	Summary
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

type Inbox struct {
	Validity uint32    `json:"validity"`
	Messages []Summary `json:"messages"`
}

func connect(ctx context.Context, host, username, password string) (*imapclient.Client, *imap.SelectData, error) {
	if password == "" || len(password) > 72 {
		return nil, nil, errors.New("Enter your mailbox password.")
	}
	dialer := tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config:    &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
	}
	connection, err := dialer.DialContext(ctx, "tcp", "mail:993")
	if err != nil {
		return nil, nil, errors.New("Could not establish a secure connection to your mailbox. Check the mail status and certificate.")
	}
	client := imapclient.New(connection, nil)
	if err := client.Login(username, password).Wait(); err != nil {
		client.Close()
		return nil, nil, errors.New("Could not sign in. Check your mailbox password.")
	}
	selected, err := client.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		client.Close()
		return nil, nil, errors.New("Could not open your inbox. Try again in a moment.")
	}
	return client, selected, nil
}

func List(ctx context.Context, host, username, password string) (Inbox, error) {
	client, selected, err := connect(ctx, host, username, password)
	if err != nil {
		return Inbox{}, err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	inbox := Inbox{Validity: selected.UIDValidity, Messages: []Summary{}}
	if selected.NumMessages == 0 {
		return inbox, nil
	}
	first := uint32(1)
	if selected.NumMessages > 25 {
		first = selected.NumMessages - 24
	}
	var set imap.SeqSet
	set.AddRange(first, selected.NumMessages)
	messages, err := client.Fetch(set, &imap.FetchOptions{UID: true, Envelope: true, Flags: true, InternalDate: true}).Collect()
	if err != nil {
		return Inbox{}, errors.New("Could not list messages. Try refreshing your inbox.")
	}
	slices.SortFunc(messages, func(a, b *imapclient.FetchMessageBuffer) int {
		return b.InternalDate.Compare(a.InternalDate)
	})
	for _, item := range messages {
		inbox.Messages = append(inbox.Messages, summarize(item))
	}
	return inbox, nil
}

const (
	rawLimit  = 256 << 10
	textLimit = 24 << 10
)

func Read(ctx context.Context, host, username, password string, validity, uid uint32) (Message, error) {
	if validity == 0 || uid == 0 {
		return Message{}, errors.New("Select an email from the inbox.")
	}
	client, selected, err := connect(ctx, host, username, password)
	if err != nil {
		return Message{}, err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	if selected.UIDValidity != validity {
		return Message{}, errors.New("Your inbox changed. Refresh it and select the message again.")
	}
	body := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: rawLimit}}
	messages, err := client.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
		UID: true, Envelope: true, Flags: true, InternalDate: true, RFC822Size: true,
		BodySection: []*imap.FetchItemBodySection{body},
	}).Collect()
	if err != nil || len(messages) != 1 || messages[0].UID != imap.UID(uid) {
		return Message{}, errors.New("This message could not be opened. Try refreshing the inbox.")
	}
	item := messages[0]
	text, truncated := extractText(item.FindBodySection(body))
	return Message{Summary: summarize(item), Text: text, Truncated: truncated || item.RFC822Size > rawLimit}, nil
}

func summarize(item *imapclient.FetchMessageBuffer) Summary {
	summary := Summary{UID: uint32(item.UID), Date: item.InternalDate, Unread: !slices.Contains(item.Flags, imap.FlagSeen)}
	if item.Envelope != nil {
		summary.Subject = item.Envelope.Subject
		if len(item.Envelope.From) != 0 {
			from := item.Envelope.From[0]
			summary.From = from.Addr()
			if from.Name != "" {
				summary.From = from.Name + " <" + summary.From + ">"
			}
		}
	}
	return summary
}

func extractText(raw []byte) (string, bool) {
	reader, _ := mail.CreateReader(bytes.NewReader(raw))
	if reader == nil {
		return "", false
	}
	defer reader.Close()
	var fallback string
	var fallbackTruncated bool
	for {
		part, err := reader.NextPart()
		if part == nil {
			break
		}
		header, ok := part.Header.(*mail.InlineHeader)
		if !ok {
			continue
		}
		contentType, _, _ := header.ContentType()
		if contentType != "text/plain" && (contentType != "text/html" || fallback != "") {
			continue
		}
		content, _ := io.ReadAll(io.LimitReader(part.Body, textLimit+1))
		truncated := len(content) > textLimit
		content = content[:min(len(content), textLimit)]
		if contentType == "text/plain" {
			return strings.TrimSpace(strings.ToValidUTF8(string(content), "�")), truncated
		}
		fallback = htmlText(content)
		fallbackTruncated = truncated
		if err != nil {
			break
		}
	}
	return fallback, fallbackTruncated
}

func htmlText(content []byte) string {
	tokenizer := html.NewTokenizer(bytes.NewReader(content))
	var output strings.Builder
	ignored := ""
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(output.String())
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			if string(name) == "script" || string(name) == "style" {
				ignored = string(name)
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if string(name) == ignored {
				ignored = ""
			}
			if ignored == "" && (string(name) == "p" || string(name) == "div" || string(name) == "li") {
				output.WriteByte('\n')
			}
		case html.TextToken:
			if ignored == "" {
				output.Write(tokenizer.Text())
			}
		}
	}
}
