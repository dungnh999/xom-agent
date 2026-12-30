package workspace

import (
	"bytes"
	stdhtml "html"
	"strings"

	"golang.org/x/net/html"
)

// Preview renders the actual HTML/CSS artifact with an allowlist. The browser
// embeds this document in a sandbox without scripts, forms or same-origin access.
func Preview(bundle Bundle) string {
	root, err := html.Parse(strings.NewReader(bundle["index.html"]))
	if err != nil {
		return ""
	}
	var out bytes.Buffer
	out.WriteString(`<!doctype html><html><head><meta name="viewport" content="width=device-width, initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">`)
	if css := bundle["styles.css"]; !strings.Contains(strings.ToLower(css), "</style") {
		out.WriteString("<style>" + css + "</style>")
	}
	out.WriteString("</head><body>")
	renderPreview(&out, root)
	out.WriteString("</body></html>")
	return out.String()
}

func renderPreview(out *bytes.Buffer, node *html.Node) {
	if node.Type == html.TextNode {
		out.WriteString(stdhtml.EscapeString(node.Data))
		return
	}
	if node.Type == html.DocumentNode {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			renderPreview(out, child)
		}
		return
	}
	if node.Type != html.ElementNode || node.Namespace != "" {
		return
	}
	tag := node.Data
	switch tag {
	case "html", "body":
		tag = ""
	case "a":
		tag = "span"
	case "br", "hr":
		out.WriteString("<" + tag + ">")
		return
	case "main", "section", "article", "aside", "header", "footer", "nav", "div", "span", "p",
		"h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "dl", "dt", "dd", "strong", "b", "i", "em",
		"small", "blockquote", "pre", "code", "table", "caption", "thead", "tbody", "tfoot", "tr", "td", "th",
		"details", "summary", "button", "label", "figure", "figcaption":
	default:
		return
	}
	if tag != "" {
		out.WriteString("<" + tag)
		for _, attr := range node.Attr {
			switch attr.Key {
			case "id", "class", "title", "style", "lang", "dir", "colspan", "rowspan", "scope", "aria-label":
				if attr.Namespace == "" {
					out.WriteString(" " + attr.Key + `="` + stdhtml.EscapeString(attr.Val) + `"`)
				}
			}
		}
		out.WriteByte('>')
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		renderPreview(out, child)
	}
	if tag != "" {
		out.WriteString("</" + tag + ">")
	}
}
