package domain

import "errors"

// ErrNotFound also covers an object of another workspace or store.
var ErrNotFound = errors.New("not found")

// ErrDraftChanged means that the draft has another number by now.
var ErrDraftChanged = errors.New("the design was changed in another window")

// ErrLeaseLost means that another worker has taken the check over.
var ErrLeaseLost = errors.New("the lease of the check ended")

// InvalidError reports a request or a file that can never be accepted.
type InvalidError struct{ Message string }

func (e *InvalidError) Error() string { return e.Message }

// PreconditionError reports a valid request or a file that the present state refuses.
type PreconditionError struct{ Message string }

func (e *PreconditionError) Error() string { return e.Message }

// ExhaustedError reports a workspace with too much work waiting.
type ExhaustedError struct{ Message string }

func (e *ExhaustedError) Error() string { return e.Message }
