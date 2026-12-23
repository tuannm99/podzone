// Package design holds the rules of designs: the layers that a person draws, the products that they are
// drawn on, and what is printed where. It has no input or output.
package design

import "fmt"

// InvalidError reports a request or a file that can never be accepted.
type InvalidError struct{ Message string }

func (e *InvalidError) Error() string { return e.Message }

// RefusedError reports a valid request that the present state refuses.
type RefusedError struct{ Message string }

func (e *RefusedError) Error() string { return e.Message }

func invalidf(format string, values ...any) error {
	return &InvalidError{Message: fmt.Sprintf(format, values...)}
}

func refusedf(format string, values ...any) error {
	return &RefusedError{Message: fmt.Sprintf(format, values...)}
}
