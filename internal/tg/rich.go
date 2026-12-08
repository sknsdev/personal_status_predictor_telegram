// rich.go — чистые билдеры Telegram Rich Messages (HTML-режим, Bot API 10.3),
// зеркальные TypeScript-библиотеке tg-rich-messages.
//
// Конвенция: каждый билдер принимает ПОЛЯННЫЙ текст и эскейпит его
// автоматически (&, <, >, ", '). Исключение — UnsafeRaw: вставляет HTML
// как есть (только доверенная разметка). Для композиции фрагментов
// (результатов других билдеров) оборачивайте их в UnsafeRaw:
//
//	Paragraph(UnsafeRaw(Bold("заголовок") + " обычный текст"))
//
// Все функции возвращают готовые HTML-фрагменты (string), которые
// склеиваются и передаются в Client.SendRichMessage / SendRichOrFallback.
package tg

import (
	"fmt"
	"strconv"
	"strings"
)

// esc экскейпит спецсимволы HTML: & < > " '.
// Зеркалит escapeText из tg-rich-messages.
func esc(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// ---- inline-билдеры ----

// Bold — <b>текст</b>.
func Bold(s string) string { return "<b>" + esc(s) + "</b>" }

// Italic — <i>текст</i>.
func Italic(s string) string { return "<i>" + esc(s) + "</i>" }

// Underline — <u>текст</u>.
func Underline(s string) string { return "<u>" + esc(s) + "</u>" }

// Strike — <s>текст</s> (зачёркнутый).
func Strike(s string) string { return "<s>" + esc(s) + "</s>" }

// Code — <code>текст</code> (inline-код).
func Code(s string) string { return "<code>" + esc(s) + "</code>" }

// Pre — <pre>…</pre>; при непустом lang — <pre><code class="language-…">…</code></pre>.
func Pre(s, lang string) string {
	if lang == "" {
		return "<pre>" + esc(s) + "</pre>"
	}
	return `<pre><code class="language-` + esc(lang) + `">` + esc(s) + "</code></pre>"
}

// Spoiler — <tg-spoiler>текст</tg-spoiler>.
func Spoiler(s string) string { return "<tg-spoiler>" + esc(s) + "</tg-spoiler>" }

// Marker — <mark>текст</mark> (выделение маркером).
func Marker(s string) string { return "<mark>" + esc(s) + "</mark>" }

// Sub — <sub>текст</sub> (нижний индекс).
func Sub(s string) string { return "<sub>" + esc(s) + "</sub>" }

// Sup — <sup>текст</sup> (верхний индекс).
func Sup(s string) string { return "<sup>" + esc(s) + "</sup>" }

// Br — <br> (перевод строки).
func Br() string { return "<br>" }

// Link — <a href="url">текст</a>; url эскейпится как атрибут.
func Link(text, url string) string {
	return `<a href="` + esc(url) + `">` + esc(text) + "</a>"
}

// UnsafeRaw вставляет html КАК ЕСТЬ, без эскейпинга.
// Используйте только с доверенной разметкой (например, с результатами
// других билдеров этого пакета).
func UnsafeRaw(html string) string { return html }

// ---- блочные билдеры ----

// Paragraph — <p>текст</p>.
func Paragraph(s string) string { return "<p>" + esc(s) + "</p>" }

// Footer — <footer>текст</footer>.
func Footer(s string) string { return "<footer>" + esc(s) + "</footer>" }

// Divider — <hr/> (горизонтальный разделитель).
func Divider() string { return "<hr/>" }

// Heading — <hN>текст</hN>, level 1..6.
//
// Решение по некорректному level: ВЕРНЁН ERROR (зеркалирует поведение
// tg-rich-messages, бросающей TgRichError 'Heading level must be an
// integer 1..6'). Без паники и без clamp: ошибка возвращается явно,
// вызывающий код решает, что делать.
func Heading(level int, s string) (string, error) {
	if level < 1 || level > 6 {
		return "", fmt.Errorf("tg.Heading: level должен быть 1..6, получен %d", level)
	}
	tag := "h" + strconv.Itoa(level)
	return "<" + tag + ">" + esc(s) + "</" + tag + ">", nil
}

// Blockquote — <blockquote>цитата</blockquote>, при expandable —
// <blockquote expandable>…</blockquote>.
func Blockquote(s string, expandable bool) string {
	open := "<blockquote>"
	if expandable {
		open = "<blockquote expandable>"
	}
	return open + esc(s) + "</blockquote>"
}

// BlockquoteCredit — <cite>автор</cite>: фрагмент-подпись, вставляемый
// внутрь содержимого Blockquote (зеркалит параметр credit библиотеки):
//
//	Blockquote(UnsafeRaw("цитата"+BlockquoteCredit("Автор")), false)
func BlockquoteCredit(credit string) string { return "<cite>" + esc(credit) + "</cite>" }

// ListOrdered — <ol>…</ol> с <li>; при start > 0 добавляется start="N".
func ListOrdered(items []string, start int) string {
	open := "<ol>"
	if start > 0 {
		open = `<ol start="` + strconv.Itoa(start) + `">`
	}
	return open + listItems(items) + "</ol>"
}

// ListBullet — <ul>…</ul> с <li>.
func ListBullet(items []string) string {
	return "<ul>" + listItems(items) + "</ul>"
}

func listItems(items []string) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString("<li>" + esc(it) + "</li>")
	}
	return b.String()
}

// Details — <details><summary>summary</summary>content</details>,
// при open — <details open>.
func Details(summary, content string, open bool) string {
	openTag := "<details>"
	if open {
		openTag = "<details open>"
	}
	return openTag + "<summary>" + esc(summary) + "</summary>" + esc(content) + "</details>"
}

// TableOpts — параметры Table.
type TableOpts struct {
	// HeaderFirstRow — первая строка rows уходит в <thead> (ячейки <th>),
	// остальные — в <tbody> (ячейки <td>).
	HeaderFirstRow bool
	Striped        bool
	Bordered       bool
	Compact        bool
	// Caption — <caption>…</caption> сразу после открывающего тега;
	// пустая строка = без caption.
	Caption string
}

// Table — <table> с строками <tr>. Атрибуты bordered/striped/compact —
// булевы, как в tg-rich-messages. При HeaderFirstRow первая строка
// становится <thead> (ячейки <th>), остальные — <tbody> (ячейки <td>).
func Table(rows [][]string, opts TableOpts) string {
	var attrs []string
	if opts.Bordered {
		attrs = append(attrs, "bordered")
	}
	if opts.Striped {
		attrs = append(attrs, "striped")
	}
	if opts.Compact {
		attrs = append(attrs, "compact")
	}
	open := "<table>"
	if len(attrs) > 0 {
		open = "<table " + strings.Join(attrs, " ") + ">"
	}
	var b strings.Builder
	b.WriteString(open)
	if opts.Caption != "" {
		b.WriteString("<caption>" + esc(opts.Caption) + "</caption>")
	}
	if opts.HeaderFirstRow && len(rows) > 0 {
		b.WriteString("<thead><tr>")
		for _, cell := range rows[0] {
			b.WriteString("<th>" + esc(cell) + "</th>")
		}
		b.WriteString("</tr></thead><tbody>")
		rows = rows[1:]
	} else if opts.HeaderFirstRow {
		b.WriteString("<tbody>")
	}
	for _, row := range rows {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>" + esc(cell) + "</td>")
		}
		b.WriteString("</tr>")
	}
	if opts.HeaderFirstRow {
		b.WriteString("</tbody>")
	}
	b.WriteString("</table>")
	return b.String()
}

// ---- фолбэк: rich-HTML -> классический sendMessage (parse_mode=HTML) ----

// richKeepTags — теги, поддерживаемые классическим sendMessage
// (parse_mode=HTML): сохраняются как есть (с атрибутами).
var richKeepTags = map[string]bool{
	"b": true, "i": true, "u": true, "s": true,
	"a": true, "code": true, "pre": true,
	"blockquote": true, "tg-spoiler": true,
}

// richDropTags — теги, выбрасываемые целиком (медиа и т.п., текста не несут).
var richDropTags = map[string]bool{
	"tg-map": true, "img": true, "video": true, "audio": true,
	"input": true, "tg-document": true, "tg-collage": true, "tg-slideshow": true,
}

// richVoidTags — теги без закрывающего (не открывают вложенность).
var richVoidTags = map[string]bool{
	"br": true, "hr": true, "tg-map": true, "img": true, "input": true,
}

// richNode — узел мини-дерева для разбора rich-HTML.
type richNode struct {
	tag      string // "" => текстовый узел
	text     string // текст текстового узла / сырые атрибуты внутри тега
	parent   *richNode
	children []*richNode
}

// parseRichHTML разбирает rich-HTML в дерево узлов.
// Рассчитан на корректную разметку, которую генерируют билдеры пакета;
// на некорректной не паникует — недооткрытые теги просто игнорируются.
func parseRichHTML(s string) *richNode {
	root := &richNode{}
	cur := root
	i := 0
	for i < len(s) {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			if rest := s[i:]; rest != "" {
				root.appendText(cur, rest)
			}
			break
		}
		if lt > 0 {
			root.appendText(cur, s[i:i+lt])
		}
		i += lt
		gt := strings.IndexByte(s[i:], '>')
		if gt < 0 {
			root.appendText(cur, s[i:])
			break
		}
		inner := s[i+1 : i+gt]
		i += gt + 1

		if strings.HasPrefix(inner, "!--") { // комментарий
			continue
		}
		if strings.HasPrefix(inner, "/") { // закрывающий тег
			name := strings.ToLower(strings.TrimSpace(inner[1:]))
			for cur != root && cur.tag != name {
				cur = cur.parent
			}
			if cur != root {
				cur = cur.parent
			}
			continue
		}
		selfClosing := strings.HasSuffix(inner, "/")
		inner = strings.TrimSuffix(inner, "/")
		name, attrs := splitTagName(inner)
		n := &richNode{tag: name, text: attrs, parent: cur}
		cur.children = append(cur.children, n)
		if !selfClosing && !richVoidTags[name] {
			cur = n
		}
	}
	return root
}

func (root *richNode) appendText(cur *richNode, text string) {
	cur.children = append(cur.children, &richNode{tag: "", text: text, parent: cur})
}

// splitTagName делит содержимое тега на имя (lowercase) и сырые атрибуты.
func splitTagName(inner string) (name, attrs string) {
	inner = strings.TrimSpace(inner)
	if i := strings.IndexAny(inner, " \t\n"); i >= 0 {
		return strings.ToLower(inner[:i]), strings.TrimSpace(inner[i+1:])
	}
	return strings.ToLower(inner), ""
}

// RichToPlainHTML конвертирует rich-HTML в безопасное подмножество,
// поддерживаемое классическим sendMessage (parse_mode=HTML):
// b/i/u/s/a/code/pre/blockquote (+expandable)/tg-spoiler сохраняются.
// Остальное конвертируется:
//
//	h1-h6        → <b>текст</b> + перевод строки
//	table        → строки «ключ: значение» (первая ячейка: остальные через запятую)
//	ol/ul/li     → строки «• пункт»
//	details      → «▸ summary» + перевод строки + содержимое
//	footer/p     → текст + перевод строки
//	hr           → разделитель «———», br → перевод строки
//	mark/sub/sup и неизвестные теги → содержимое без тега
//	медиа (tg-map, img, video, audio, tg-document, …) → удаляются
//
// Текстовые узлы проходят как есть (они уже эскейплены билдерами).
func RichToPlainHTML(html string) string {
	root := parseRichHTML(html)
	var b strings.Builder
	for _, n := range root.children {
		writePlainNode(&b, n)
	}
	return b.String()
}

// inlineOf сериализует детей узла как строку (для ячеек таблицы и т.п.).
func inlineOf(n *richNode) string {
	var b strings.Builder
	for _, c := range n.children {
		writePlainNode(&b, c)
	}
	return b.String()
}

func writePlainTag(b *strings.Builder, n *richNode) {
	b.WriteString("<" + n.tag)
	if n.text != "" {
		b.WriteString(" " + n.text)
	}
	b.WriteString(">")
	for _, c := range n.children {
		writePlainNode(b, c)
	}
	b.WriteString("</" + n.tag + ">")
}

func writePlainNode(b *strings.Builder, n *richNode) {
	if n.tag == "" {
		b.WriteString(n.text)
		return
	}
	switch {
	case richKeepTags[n.tag]:
		writePlainTag(b, n)
	case richDropTags[n.tag]:
		// выбрасывается целиком
	case n.tag == "br":
		b.WriteString("\n")
	case n.tag == "hr":
		b.WriteString("\n———\n")
	case n.tag >= "h1" && n.tag <= "h6":
		b.WriteString("<b>")
		for _, c := range n.children {
			writePlainNode(b, c)
		}
		b.WriteString("</b>\n")
	case n.tag == "p" || n.tag == "footer":
		for _, c := range n.children {
			writePlainNode(b, c)
		}
		b.WriteString("\n")
	case n.tag == "tr":
		b.WriteString(plainTableRow(n))
		b.WriteString("\n")
	case n.tag == "summary":
		b.WriteString("▸ ")
		for _, c := range n.children {
			writePlainNode(b, c)
		}
		b.WriteString("\n")
	case n.tag == "li":
		b.WriteString("• ")
		for _, c := range n.children {
			writePlainNode(b, c)
		}
		b.WriteString("\n")
	case n.tag == "details":
		for _, c := range n.children {
			writePlainNode(b, c)
		}
		b.WriteString("\n")
	default:
		// table/thead/tbody, th/td вне tr, mark/sub/sup/cite, ol/ul
		// (их li обрабатывает кейс выше) и прочие незнакомые теги —
		// прозрачно: содержимое без тега.
		for _, c := range n.children {
			writePlainNode(b, c)
		}
	}
}

// plainTableRow собирает строку таблицы «ключ: значение»:
// при 2+ ячейках — «первая: остальные через запятую», при одной — как есть.
func plainTableRow(tr *richNode) string {
	var cells []string
	for _, c := range tr.children {
		if c.tag == "th" || c.tag == "td" {
			cells = append(cells, inlineOf(c))
		}
	}
	switch len(cells) {
	case 0:
		return ""
	case 1:
		return cells[0]
	default:
		return cells[0] + ": " + strings.Join(cells[1:], ", ")
	}
}
