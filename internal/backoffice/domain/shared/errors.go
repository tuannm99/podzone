package shared

// FieldError reports an input field that is missing or invalid.
type FieldError struct {
	Field   string
	Message string
}

func NewFieldError(field string, message string) *FieldError {
	return &FieldError{Field: field, Message: message}
}

func (e *FieldError) Error() string { return e.Message }

// ConflictError reports a value that is already used, or a stale write.
type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string { return e.Message }

// PreconditionError reports a valid request that the present state refuses.
type PreconditionError struct {
	Message string
}

func (e *PreconditionError) Error() string { return e.Message }

// NotFoundError reports an object that does not exist in the store of the request.
type NotFoundError struct {
	Message string
}

func (e *NotFoundError) Error() string { return e.Message }
