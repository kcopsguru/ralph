// Package printer writes a command's output and keeps the first write error, so a command checks it once.
package printer

import (
	"fmt"
	"io"
)

// Printer writes to an io.Writer; after a failed write it writes nothing more.
type Printer struct {
	w   io.Writer
	err error
}

// New returns a Printer that writes to w.
func New(w io.Writer) *Printer { return &Printer{w: w} }

// Printf writes like fmt.Fprintf.
func (p *Printer) Printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}

// Println writes like fmt.Fprintln.
func (p *Printer) Println(args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintln(p.w, args...)
	}
}

// Err returns the first write error.
func (p *Printer) Err() error {
	if p.err != nil {
		return fmt.Errorf("write output: %w", p.err)
	}
	return nil
}
