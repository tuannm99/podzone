package orders

// InvalidError says which field of a request is wrong.
type InvalidError struct{ Field, Message string }

func (e *InvalidError) Error() string { return e.Message }

// RefusedError says why a valid request cannot be done now.
type RefusedError struct{ Message string }

func (e *RefusedError) Error() string { return e.Message }

func wrong(field, message string) error { return &InvalidError{Field: field, Message: message} }

func refuse(message string) error { return &RefusedError{Message: message} }
