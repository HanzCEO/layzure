package mailbox

import (
	"bytes"
	"cmp"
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
	To      string    `json:"to"`
	Date    time.Time `json:"date"`
	Unread  bool      `json:"unread"`
}

type Message struct {
	Summary
	Text          string `json:"text"`
	HTML          string `json:"html,omitempty"`
	Truncated     bool   `json:"truncated"`
	HTMLTruncated bool   `json:"htmlTruncated,omitempty"`
}

type Inbox struct {
	Validity uint32    `json:"validity"`
	Messages []Summary `json:"messages"`
	HasOlder bool      `json:"hasOlder"`
}

func connect(ctx context.Context, host, username, password string) (*imapclient.Client, error) {
	if password == "" || len(password) > 72 {
		return nil, errors.New("Enter your mailbox password.")
	}
	dialer := tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config:    &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
	}
	connection, err := dialer.DialContext(ctx, "tcp", "mail:993")
	if err != nil {
		return nil, errors.New("Could not establish a secure connection to your mailbox. Check the mail status and certificate.")
	}
	client := imapclient.New(connection, nil)
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	if err := client.Login(username, password).Wait(); err != nil {
		client.Close()
		return nil, errors.New("Could not sign in. Check your mailbox password.")
	}
	return client, nil
}

func Authenticate(ctx context.Context, host, username, password string) error {
	client, err := connect(ctx, host, username, password)
	if err != nil {
		return err
	}
	return client.Close()
}

func folderName(folder string) (string, error) {
	switch folder {
	case "", "inbox":
		return "INBOX", nil
	case "sent":
		return "Sent", nil
	default:
		return "", errors.New("Choose Inbox or Sent.")
	}
}

const pageSize = 25

func List(ctx context.Context, host, username, password, folder, query string, page int) (Inbox, error) {
	name, err := folderName(folder)
	if err != nil {
		return Inbox{}, err
	}
	query = strings.TrimSpace(query)
	if len(query) > 240 || strings.ContainsAny(query, "\r\n\x00") {
		return Inbox{}, errors.New("Enter a shorter search on one line.")
	}
	if page < 0 || page > 1_000_000 {
		return Inbox{}, errors.New("Choose a valid message page.")
	}
	client, err := connect(ctx, host, username, password)
	if err != nil {
		return Inbox{}, err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	selected, err := client.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return Inbox{}, errors.New("Could not open this folder. Try again in a moment.")
	}
	inbox := Inbox{Validity: selected.UIDValidity, Messages: []Summary{}}
	offset := page * pageSize
	var set imap.NumSet
	if query == "" {
		if selected.NumMessages <= uint32(offset) {
			return inbox, nil
		}
		last := selected.NumMessages - uint32(offset)
		var sequences imap.SeqSet
		sequences.AddRange(last-min(last, pageSize)+1, last)
		set, inbox.HasOlder = sequences, last > pageSize
	} else {
		uids, older, err := searchPage(client, query, offset)
		if err != nil {
			return Inbox{}, errors.New("Could not search this folder. Try refreshing it.")
		}
		if len(uids) == 0 {
			return inbox, nil
		}
		set, inbox.HasOlder = imap.UIDSetNum(uids...), older
	}
	messages, err := client.Fetch(set, &imap.FetchOptions{UID: true, Envelope: true, Flags: true, InternalDate: true}).Collect()
	if err != nil {
		return Inbox{}, errors.New("Could not list messages. Try refreshing this folder.")
	}
	slices.SortFunc(messages, func(a, b *imapclient.FetchMessageBuffer) int {
		if order := b.InternalDate.Compare(a.InternalDate); order != 0 {
			return order
		}
		return cmp.Compare(b.UID, a.UID)
	})
	for _, item := range messages {
		inbox.Messages = append(inbox.Messages, summarize(item))
	}
	return inbox, nil
}

func searchPage(client *imapclient.Client, query string, offset int) ([]imap.UID, bool, error) {
	criteria := &imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{
		{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: query}}},
		{Or: [][2]imap.SearchCriteria{{
			{Header: []imap.SearchCriteriaHeaderField{{Key: "From", Value: query}}},
			{Header: []imap.SearchCriteriaHeaderField{{Key: "To", Value: query}}},
		}}},
	}}}
	result, err := client.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, false, err
	}
	uids := result.AllUIDs()
	slices.Sort(uids)
	last := len(uids) - offset
	if last <= 0 {
		return nil, false, nil
	}
	return uids[max(0, last-pageSize):last], last > pageSize, nil
}

const (
	rawLimit  = 256 << 10
	textLimit = 24 << 10
	htmlLimit = 96 << 10
)

func Read(ctx context.Context, host, username, password, folder string, validity, uid uint32, markRead bool) (Message, error) {
	if validity == 0 || uid == 0 {
		return Message{}, errors.New("Select a message first.")
	}
	name, err := folderName(folder)
	if err != nil {
		return Message{}, err
	}
	client, err := connect(ctx, host, username, password)
	if err != nil {
		return Message{}, err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	markRead = markRead && name == "INBOX"
	selected, err := client.Select(name, &imap.SelectOptions{ReadOnly: !markRead}).Wait()
	if err != nil {
		return Message{}, errors.New("Could not open this folder. Try refreshing it.")
	}
	if selected.UIDValidity != validity {
		return Message{}, errors.New("This folder changed. Refresh it and select the message again.")
	}
	body := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: rawLimit}}
	set := imap.UIDSetNum(imap.UID(uid))
	messages, err := client.Fetch(set, &imap.FetchOptions{
		UID: true, Envelope: true, Flags: true, InternalDate: true, RFC822Size: true,
		BodySection: []*imap.FetchItemBodySection{body},
	}).Collect()
	if err != nil || len(messages) != 1 || messages[0].UID != imap.UID(uid) {
		return Message{}, errors.New("This message could not be opened. Try refreshing the folder.")
	}
	item := messages[0]
	summary := summarize(item)
	if markRead && summary.Unread {
		err := client.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close()
		if err != nil {
			return Message{}, errors.New("Could not mark this message as read. Try opening it again.")
		}
		summary.Unread = false
	}
	message := extractBody(item.FindBodySection(body))
	message.Summary = summary
	if item.RFC822Size > rawLimit {
		message.Truncated = true
		message.HTMLTruncated = message.HTML != ""
	}
	return message, nil
}

func summarize(item *imapclient.FetchMessageBuffer) Summary {
	summary := Summary{UID: uint32(item.UID), Date: item.InternalDate, Unread: !slices.Contains(item.Flags, imap.FlagSeen)}
	if item.Envelope != nil {
		summary.Subject = item.Envelope.Subject
		summary.From = formatAddresses(item.Envelope.From[:min(1, len(item.Envelope.From))])
		summary.To = formatAddresses(item.Envelope.To)
	}
	return summary
}

func formatAddresses(addresses []imap.Address) string {
	var formatted []string
	for _, address := range addresses {
		if value := address.Addr(); value != "" {
			if address.Name != "" {
				value = address.Name + " <" + value + ">"
			}
			formatted = append(formatted, value)
		}
	}
	return strings.Join(formatted, ", ")
}

func extractBody(raw []byte) Message {
	reader, _ := mail.CreateReader(bytes.NewReader(raw))
	if reader == nil {
		return Message{}
	}
	defer reader.Close()
	var plain, rich string
	var htmlPreview []byte
	var plainTruncated, richTruncated bool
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
		switch {
		case contentType == "text/plain" && plain == "":
			content, _ := io.ReadAll(io.LimitReader(part.Body, textLimit+1))
			plainTruncated = len(content) > textLimit
			plain = strings.TrimSpace(strings.ToValidUTF8(string(content[:min(len(content), textLimit)]), "�"))
		case contentType == "text/html" && rich == "":
			content, _ := io.ReadAll(io.LimitReader(part.Body, htmlLimit+1))
			richTruncated = len(content) > htmlLimit
			rich = renderEmailHTML(content[:min(len(content), htmlLimit)])
			if rich != "" || htmlPreview == nil {
				htmlPreview = content[:min(len(content), textLimit+1)]
			}
		}
		if err != nil || (plain != "" && rich != "") {
			break
		}
	}
	if plain == "" && len(htmlPreview) > 0 {
		plainTruncated = len(htmlPreview) > textLimit
		plain = htmlText(htmlPreview[:min(len(htmlPreview), textLimit)])
	}
	return Message{Text: plain, HTML: rich, Truncated: plainTruncated, HTMLTruncated: rich != "" && richTruncated}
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
