package cli

import (
	"errors"
	"fmt"
)

// ExitError ends ralph with Code and no "Error:" line, e.g. 130 after Ctrl-C in task loop.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// ExitCode is the process exit code for an error returned by Execute: 0 for nil, the code of an ExitError, else 1.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	return 1
}
