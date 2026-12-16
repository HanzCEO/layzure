package mailbox

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func renderEmailHTML(content []byte) string {
	document, err := html.Parse(bytes.NewReader(content))
	if err != nil {
		return ""
	}
	output := &html.Node{Type: html.DocumentNode}
	copyEmailFormatting(output, document)
	var rendered bytes.Buffer
	if err := html.Render(&rendered, output); err != nil {
		return ""
	}
	return strings.TrimSpace(rendered.String())
}

// Rebuild the message with app-controlled formatting. Sender attributes are
// discarded except for links that use an allowed protocol.
func copyEmailFormatting(parent, source *html.Node) {
	switch source.Type {
	case html.TextNode:
		parent.AppendChild(&html.Node{Type: html.TextNode, Data: source.Data})
		return
	case html.ElementNode:
		if source.Namespace != "" {
			return
		}
		switch source.DataAtom {
		case atom.Head, atom.Script, atom.Style, atom.Template, atom.Noscript, atom.Iframe,
			atom.Object, atom.Form, atom.Button, atom.Select, atom.Textarea:
			return
		case atom.A, atom.P, atom.Div, atom.Span, atom.Br, atom.Hr,
			atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
			atom.B, atom.Strong, atom.I, atom.Em, atom.U, atom.S, atom.Del, atom.Sub, atom.Sup,
			atom.Blockquote, atom.Pre, atom.Code, atom.Ul, atom.Ol, atom.Li,
			atom.Table, atom.Caption, atom.Thead, atom.Tbody, atom.Tfoot, atom.Tr, atom.Th, atom.Td:
			element := &html.Node{Type: html.ElementNode, DataAtom: source.DataAtom, Data: source.DataAtom.String()}
			if source.DataAtom == atom.A {
				for _, attribute := range source.Attr {
					if attribute.Namespace == "" && attribute.Key == "href" && allowedEmailLink(attribute.Val) {
						element.Attr = []html.Attribute{
							{Key: "href", Val: strings.TrimSpace(attribute.Val)},
							{Key: "target", Val: "_blank"},
							{Key: "rel", Val: "noopener noreferrer"},
						}
						break
					}
				}
			}
			parent.AppendChild(element)
			parent = element
		}
	}
	for child := source.FirstChild; child != nil; child = child.NextSibling {
		copyEmailFormatting(parent, child)
	}
}

func allowedEmailLink(value string) bool {
	link, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return false
	}
	switch link.Scheme {
	case "https", "http":
		return link.Hostname() != "" && link.User == nil
	case "mailto":
		return link.Opaque != ""
	default:
		return false
	}
}
