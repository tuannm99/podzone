package checkoutpb

import "google.golang.org/grpc/codes"

// Broken is the name of a code that tells of something broken, and "" when the caller got an answer, such as that a
// product is sold out, or did not wait for one.
func Broken(code codes.Code) string {
	switch code {
	case codes.OK, codes.Canceled, codes.NotFound, codes.InvalidArgument, codes.FailedPrecondition:
		return ""
	}
	return code.String()
}
