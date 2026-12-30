package email

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// trustedLinks is the only place a link in an email may lead.
const trustedLinks = "https://github.com/"

// Outlook on Windows supports only simple CSS, so this stays basic.
const (
	pageStart = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><style>
body { font-family: "Segoe UI", Arial, sans-serif; font-size: 15px; line-height: 1.5; color: #1f2328; }
h1 { font-size: 22px; }
h2 { font-size: 18px; margin-top: 24px; }
h3 { font-size: 15px; }
code, pre { font-family: Consolas, monospace; font-size: 13px; background-color: #f3f4f6; }
pre { padding: 12px; }
table { border-collapse: collapse; }
th, td { border: 1px solid #d1d5db; padding: 6px 10px; text-align: left; }
hr { border: 0; border-top: 1px solid #d1d5db; margin-top: 24px; }
</style></head><body>
`
	pageEnd = "</body></html>\n"
)

// A report describes a repo that other people can write to, so its text could
// have been shaped by someone hostile. goldmark drops raw HTML by default;
// safeLinks takes care of links and images.
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.Table),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(safeLinks{}, 100))),
)

func render(report string) (string, error) {
	var page bytes.Buffer
	page.WriteString(pageStart)
	if err := markdown.Convert([]byte(report), &page); err != nil {
		return "", err
	}
	page.WriteString(pageEnd)
	return page.String(), nil
}

type safeLinks struct{}

func (safeLinks) RegisterFuncs(register renderer.NodeRendererFuncRegisterer) {
	register.Register(ast.KindLink, renderLink)
	register.Register(ast.KindAutoLink, renderAutoLink)
	register.Register(ast.KindImage, renderImage)
}

// renderLink keeps links to GitHub. For any other, it shows the address as text
// after the label, so a label can't hide where it leads.
func renderLink(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	destination := string(node.(*ast.Link).Destination)
	switch trusted := strings.HasPrefix(destination, trustedLinks); {
	case trusted && entering:
		w.WriteString(`<a href="`)
		w.Write(util.EscapeHTML(util.URLEscape([]byte(destination), true)))
		w.WriteString(`">`)
	case trusted:
		w.WriteString("</a>")
	case !entering:
		w.WriteString(" (")
		w.Write(util.EscapeHTML([]byte(destination)))
		w.WriteString(")")
	}
	return ast.WalkContinue, nil
}

// renderAutoLink handles a bare address, such as <https://example.com>.
func renderAutoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		w.Write(util.EscapeHTML(node.(*ast.AutoLink).Label(source)))
	}
	return ast.WalkContinue, nil
}

// renderImage leaves only the image's description. Loading an image tells its
// host that the email was opened, and its address could carry data out.
func renderImage(util.BufWriter, []byte, ast.Node, bool) (ast.WalkStatus, error) {
	return ast.WalkContinue, nil
}
