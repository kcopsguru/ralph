package printer

import (
	"bytes"
	"errors"
	"testing"
)

type failAfter struct {
	n   int
	buf bytes.Buffer
}

func (f *failAfter) Write(b []byte) (int, error) {
	if f.n == 0 {
		return 0, errors.New("closed")
	}
	f.n--
	return f.buf.Write(b)
}

func TestPrinter(t *testing.T) {
	var buf bytes.Buffer
	p := New(&buf)
	p.Printf("%s=%d\n", "a", 1)
	p.Println("b", 2)
	if buf.String() != "a=1\nb 2\n" || p.Err() != nil {
		t.Fatalf("got %q, %v", buf.String(), p.Err())
	}

	w := &failAfter{n: 1}
	p = New(w)
	p.Println("one")
	p.Println("two")
	p.Println("three")
	if w.buf.String() != "one\n" {
		t.Fatalf("wrote %q after an error", w.buf.String())
	}
	if p.Err() == nil || p.Err().Error() != "write output: closed" {
		t.Fatalf("error %v", p.Err())
	}
}
