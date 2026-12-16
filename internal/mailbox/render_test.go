package mailbox

import (
	"strings"
	"testing"
)

func TestRenderEmailHTML(t *testing.T) {
	content := `<html><head><base href="https://other.example/"><title>Hidden title</title></head><body>
<h2>Order update</h2><p id="account" onclick="alert(1)" style="background:url(https://tracker.example/)">Hello <strong>there</strong> &lt;tag&gt;.</p>
<blockquote>Earlier message</blockquote><ul><li>One</li></ul><table><tr><td>Two</td></tr></table>
<a href="https://example.com/order?a=1&amp;b=2" ping="https://tracker.example" target="inbox">See order</a>
<a href="mailto:help@example.com">Contact us</a><a href="javas&#99;ript:alert(1)">Unsafe link</a>
<a href="java&#10;script:alert(1)">Obfuscated link</a><a href="//tracker.example/path">Relative link</a>
<a href="data:text/html,content">Data link</a><a href="/api/inbox">Local link</a>
<img src="https://tracker.example/pixel"><img srcset="https://tracker.example/photo 2x">
<script>Script content</script><style>Style content</style><iframe src="https://other.example">Frame content</iframe>
<form action="https://other.example"><input name="password"><button>Submit form</button></form>
<template>Template content</template><svg><foreignObject><p>Foreign content</p></foreignObject></svg>
</body></html>`
	rendered := renderEmailHTML([]byte(content))
	for _, want := range []string{
		`<h2>Order update</h2>`, `<p>Hello <strong>there</strong> &lt;tag&gt;.</p>`,
		`<blockquote>Earlier message</blockquote>`, `<ul><li>One</li></ul>`, `<td>Two</td>`,
		`<a href="https://example.com/order?a=1&amp;b=2" target="_blank" rel="noopener noreferrer">See order</a>`,
		`<a href="mailto:help@example.com" target="_blank" rel="noopener noreferrer">Contact us</a>`,
		`<a>Unsafe link</a>`, `<a>Obfuscated link</a>`, `<a>Relative link</a>`, `<a>Data link</a>`, `<a>Local link</a>`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered email lacks %q:\n%s", want, rendered)
		}
	}
	for _, unsafe := range []string{
		`Hidden title`, `onclick`, `style=`, `id=`, `ping=`, `tracker.example`, `<img`, `<base`,
		`Script content`, `Style content`, `Frame content`, `Submit form`, `Template content`, `Foreign content`, `other.example`,
	} {
		if strings.Contains(rendered, unsafe) {
			t.Errorf("rendered email contains %q:\n%s", unsafe, rendered)
		}
	}
}

func TestExtractBody(t *testing.T) {
	t.Run("alternative", func(t *testing.T) {
		raw := "Content-Type: multipart/alternative; boundary=version\r\n\r\n" +
			"--version\r\nContent-Type: text/plain\r\n\r\nPlain version.\r\n" +
			"--version\r\nContent-Type: text/html\r\n\r\n<p>Rich <em>version</em>.</p>\r\n--version--\r\n"
		body := extractBody([]byte(raw))
		if body.Text != "Plain version." || body.HTML != `<p>Rich <em>version</em>.</p>` || body.Truncated || body.HTMLTruncated {
			t.Errorf("unexpected message body: %+v", body)
		}
	})

	t.Run("HTML only", func(t *testing.T) {
		body := extractBody([]byte("Content-Type: text/html\r\n\r\n<p>One</p><p>Two</p>"))
		if body.Text != "One\nTwo" || body.HTML != `<p>One</p><p>Two</p>` {
			t.Errorf("unexpected message body: %+v", body)
		}
	})

	t.Run("plain text", func(t *testing.T) {
		body := extractBody([]byte("Content-Type: text/plain\r\n\r\n<aside>Show literally</aside>"))
		if body.Text != "<aside>Show literally</aside>" || body.HTML != "" {
			t.Errorf("unexpected message body: %+v", body)
		}
	})

	t.Run("separate preview limits", func(t *testing.T) {
		body := extractBody([]byte("Content-Type: text/html\r\n\r\n" + strings.Repeat("a", textLimit+1)))
		if !body.Truncated || body.HTMLTruncated || len(body.HTML) != textLimit+1 {
			t.Errorf("unexpected preview limits: text truncated = %t, HTML truncated = %t, HTML length = %d", body.Truncated, body.HTMLTruncated, len(body.HTML))
		}
	})
}
