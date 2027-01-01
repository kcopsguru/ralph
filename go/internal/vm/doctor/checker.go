package doctor

import (
	"strings"

	"github.com/kcopsguru/ralph/internal/printer"
)

// checker prints check results and counts the failed ones.
type checker struct {
	p     *printer.Printer
	fails int
}

func (c *checker) section(title string) { c.p.Println(title) }

// check runs fn and prints "ok" with the first line of its output, or "FAIL" with the last 5 lines.
func (c *checker) check(name string, fn func() (string, error)) {
	out, err := fn()
	if err == nil {
		c.line("ok", name, firstLine(out))
		return
	}
	c.fails++
	c.p.Printf("  FAIL  %s\n", name)
	if strings.TrimSpace(out) == "" {
		out = err.Error()
	}
	for _, l := range lastLines(out, 5) {
		c.p.Printf("          %s\n", l)
	}
}

// line prints one result line: "  <mark>  <name padded to 28> <text>".
func (c *checker) line(mark, name, text string) {
	c.p.Printf("  %-4s  %-28s %s\n", mark, name, text)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func lastLine(s string) string {
	lines := lastLines(s, 1)
	return lines[0]
}

func lastLines(s string, n int) []string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
