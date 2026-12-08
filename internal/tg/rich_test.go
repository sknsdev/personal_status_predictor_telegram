package tg

import (
	"strings"
	"testing"
)

func TestEscAllSpecials(t *testing.T) {
	got := esc(`&<>"'`)
	want := "&amp;&lt;&gt;&quot;&#39;"
	if got != want {
		t.Fatalf("esc: got %q, want %q", got, want)
	}
	if esc("a&b < c") != "a&amp;b &lt; c" {
		t.Fatalf("esc: unexpected %q", esc("a&b < c"))
	}
}

func TestHeading(t *testing.T) {
	got, err := Heading(2, "x")
	if err != nil {
		t.Fatalf("Heading: unexpected error: %v", err)
	}
	if got != "<h2>x</h2>" {
		t.Fatalf("Heading: got %q, want %q", got, "<h2>x</h2>")
	}
	// Выход за диапазон 1..6 — ошибка (зеркалит TgRichError библиотеки).
	for _, bad := range []int{0, -1, 7, 100} {
		if _, err := Heading(bad, "x"); err == nil {
			t.Fatalf("Heading(%d): expected error, got nil", bad)
		}
	}
}

func TestBlockquoteExpandable(t *testing.T) {
	got := Blockquote("q", true)
	if got != "<blockquote expandable>q</blockquote>" {
		t.Fatalf("Blockquote expandable: got %q", got)
	}
	if got := Blockquote("q", false); got != "<blockquote>q</blockquote>" {
		t.Fatalf("Blockquote plain: got %q", got)
	}
}

func TestListOrderedEscapes(t *testing.T) {
	got := ListOrdered([]string{"a&b", "c<d"}, 3)
	want := `<ol start="3"><li>a&amp;b</li><li>c&lt;d</li></ol>`
	if got != want {
		t.Fatalf("ListOrdered: got %q, want %q", got, want)
	}
	if got := ListBullet([]string{"x&y"}); got != "<ul><li>x&amp;y</li></ul>" {
		t.Fatalf("ListBullet: got %q", got)
	}
}

func TestRichToPlainHTML(t *testing.T) {
	in := "<h1>Привет</h1><table><tr><th>a</th></tr></table><b>жирный</b>"
	got := RichToPlainHTML(in)
	if !strings.Contains(got, "<b>жирный</b>") {
		t.Fatalf("RichToPlainHTML: %q must contain <b>жирный</b>", got)
	}
	if strings.Contains(got, "<table") {
		t.Fatalf("RichToPlainHTML: %q must not contain <table", got)
	}
	if strings.Contains(got, "<h1") {
		t.Fatalf("RichToPlainHTML: %q must not contain <h1", got)
	}
}

func TestRichToPlainHTMLConversions(t *testing.T) {
	// details → «▸ summary» + контент, ol/li → «• », hr → разделитель.
	in := Details("Сводка", "детали", false) +
		ListOrdered([]string{"один", "два"}, 1) +
		Divider() +
		Blockquote("цитата", true) + Spoiler("спойлер") + Pre("code", "go") + Br() + Br() +
		Table([][]string{{"ключ", "значение"}, {"a", "b"}}, TableOpts{HeaderFirstRow: true, Bordered: true}) +
		Marker("marked") + Sub("sub") + Sup("sup")
	got := RichToPlainHTML(in)

	for _, want := range []string{"▸ Сводка", "• один", "• два", "———", "<blockquote expandable>цитата</blockquote>", "<tg-spoiler>спойлер</tg-spoiler>", `<pre><code class="language-go">code</code></pre>`, "ключ: значение", "a: b"} {
		if !strings.Contains(got, want) {
			t.Fatalf("RichToPlainHTML: %q must contain %q", got, want)
		}
	}
	for _, banned := range []string{"<details", "<summary", "<ol", "<li", "<ul", "<hr", "<table", "<mark", "<sub", "<sup"} {
		if strings.Contains(got, banned) {
			t.Fatalf("RichToPlainHTML: %q must not contain %q", got, banned)
		}
	}
	// mark/sub/sup — содержимое сохранено, теги сняты.
	if !strings.Contains(got, "marked") || !strings.Contains(got, "sub") || !strings.Contains(got, "sup") {
		t.Fatalf("RichToPlainHTML: unwrapped content lost: %q", got)
	}
}

func TestRichMethodUnavailable(t *testing.T) {
	cases := []struct {
		err  string
		want bool
	}{
		{"tg sendRichMessage: METHOD_NOT_FOUND", true},
		{"tg sendRichMessage: Method not found", true},
		{"tg sendRichMessage: HTTP 404: {\"ok\":false}", true},
		{"tg sendRichMessage: chat not found", false},
	}
	for _, c := range cases {
		if got := richMethodUnavailable(errString(c.err)); got != c.want {
			t.Fatalf("richMethodUnavailable(%q) = %v, want %v", c.err, got, c.want)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }
