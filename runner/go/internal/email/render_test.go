package email

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	for name, test := range map[string]struct {
		markdown string
		want     string
		never    []string
	}{
		"formatting":     {"**Bold** and `code`", "<strong>Bold</strong> and <code>code</code>", nil},
		"table":          {"| a |\n|---|\n| 1 |", "<td>1</td>", nil},
		"trusted link":   {"[PR 7](https://github.com/o/r/pull/7)", `<a href="https://github.com/o/r/pull/7">PR 7</a>`, nil},
		"other link":     {"[Sign in](https://evil.example/x)", "Sign in (https://evil.example/x)", []string{"<a", "href"}},
		"other host":     {"[PR](https://gitlab.com/o/r)", "PR (https://gitlab.com/o/r)", []string{"<a"}},
		"lookalike link": {"[PR](https://github.com.evil.example/)", "PR (https://github.com.evil.example/)", []string{"<a"}},
		"script link":    {"[x](javascript:alert(1))", "x (javascript:alert(1))", []string{"<a", "href"}},
		"bare address":   {"<https://evil.example/>", "https://evil.example/", []string{"<a"}},
		"quote in link":  {`[x](<https://github.com/"onclick="y>)`, ">x</a>", []string{`"onclick`}},
		"image":          {"![a chart](https://evil.example/?data=1)", "a chart", []string{"<img", "evil.example"}},
		"raw HTML":       {"Hi <img src=x onerror=alert(1)>\n\n<script>alert(1)</script>", "Hi ", []string{"<img", "<script"}},
	} {
		t.Run(name, func(t *testing.T) {
			page, err := render(newMarkdown("https://github.com/"), test.markdown)
			if err != nil {
				t.Fatal(err)
			}
			body := page[strings.Index(page, "<body>"):]
			if !strings.Contains(body, test.want) {
				t.Errorf("want %q in:\n%s", test.want, body)
			}
			for _, never := range test.never {
				if strings.Contains(body, never) {
					t.Errorf("found %q in:\n%s", never, body)
				}
			}
		})
	}
}
