package settings

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

var assignment = regexp.MustCompile(`^(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)

// Parse reads NAME=value lines: empty lines and # comments are skipped; "export " in front, a trailing
// " # comment" and quotes around the value ("a b", 'a b') are removed. Values are never expanded. Any other
// line is an error "<name>:<line>: not a NAME=value line".
func Parse(name string, r io.Reader) (map[string]string, error) {
	values := map[string]string{}
	scanner := bufio.NewScanner(r)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := parseLine(line)
		if !ok {
			return nil, fmt.Errorf("%s:%d: not a NAME=value line", name, n)
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return values, nil
}

// ParseFile parses the file at path (see Parse). A missing file has no values.
func ParseFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return Parse(path, bytes.NewReader(data))
}

func parseLine(line string) (key, value string, ok bool) {
	m := assignment.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	key, rest := m[1], m[2]
	if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
		end := strings.IndexByte(rest[1:], rest[0])
		if end < 0 {
			return "", "", false
		}
		value, rest = rest[1:end+1], rest[end+2:]
		if !isComment(rest) {
			return "", "", false
		}
		return key, value, true
	}
	value, comment := rest, ""
	if i := strings.IndexAny(rest, " \t"); i >= 0 {
		value, comment = rest[:i], rest[i:]
	}
	if !isComment(comment) || strings.ContainsAny(value, `"'`) {
		return "", "", false
	}
	return key, value, true
}

// isComment reports whether s is empty, or blanks followed by a # comment.
func isComment(s string) bool {
	if s == "" {
		return true
	}
	trimmed := strings.TrimLeft(s, " \t")
	return len(trimmed) < len(s) && (trimmed == "" || trimmed[0] == '#')
}
