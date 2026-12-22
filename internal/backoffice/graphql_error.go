package backoffice

import (
	"context"
	"errors"
	"strings"

	"github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

const (
	graphQLErrorCodeUnauthenticated = "UNAUTHENTICATED"
	graphQLErrorCodeForbidden       = "FORBIDDEN"
	graphQLErrorCodeNotFound        = "NOT_FOUND"
	graphQLErrorCodeTenantMismatch  = "TENANT_MISMATCH"
	graphQLErrorCodeFailed          = "FAILED_PRECONDITION"
	graphQLErrorCodeBadUserInput    = "BAD_USER_INPUT"
	graphQLErrorCodeConflict        = "CONFLICT"
	graphQLErrorCodeInternal        = "INTERNAL"
)

func graphQLErrorResponse(ctx context.Context, err error) *graphql.Response {
	return &graphql.Response{Errors: gqlerror.List{graphQLError(ctx, err)}}
}

func graphQLError(ctx context.Context, err error) *gqlerror.Error {
	if err == nil {
		err = errors.New("request failed")
	}

	var gqlErr *gqlerror.Error
	if ctx == nil {
		gqlErr = &gqlerror.Error{Message: err.Error()}
	} else {
		gqlErr = graphql.DefaultErrorPresenter(ctx, err)
	}
	if gqlErr.Extensions == nil {
		gqlErr.Extensions = map[string]any{}
	}

	var permissionErr *PermissionDeniedError
	var permissionMappingErr *PermissionMappingError
	var tenantMismatchErr *TenantMismatchError
	var fieldErr *shared.FieldError
	var conflictErr *shared.ConflictError
	var preconditionErr *shared.PreconditionError
	var notFoundErr *shared.NotFoundError
	switch {
	case errors.As(err, &permissionErr):
		gqlErr.Message = permissionErr.Error()
		gqlErr.Extensions["code"] = graphQLErrorCodeForbidden
		gqlErr.Extensions["permission"] = permissionErr.Permission
		gqlErr.Extensions["resource"] = permissionErr.Resource
	case errors.As(err, &permissionMappingErr):
		gqlErr.Message = permissionMappingErr.Error()
		gqlErr.Extensions["code"] = graphQLErrorCodeInternal
		gqlErr.Extensions["field"] = permissionMappingErr.Object + "." + permissionMappingErr.Field
	case errors.As(err, &tenantMismatchErr):
		gqlErr.Message = tenantMismatchErr.Error()
		gqlErr.Extensions["code"] = graphQLErrorCodeTenantMismatch
	// Typed errors go before the checks below, which look for words: a product may be
	// called "Session hoodie".
	case errors.As(err, &fieldErr):
		gqlErr.Extensions["code"] = graphQLErrorCodeBadUserInput
		gqlErr.Extensions["field"] = fieldErr.Field
	case errors.Is(err, collection.ErrInvalidQuery):
		gqlErr.Extensions["code"] = graphQLErrorCodeBadUserInput
	case errors.As(err, &conflictErr):
		gqlErr.Extensions["code"] = graphQLErrorCodeConflict
	case errors.Is(err, ddd.ErrVersionConflict):
		gqlErr.Message = "it was changed by someone else; reload it and try again"
		gqlErr.Extensions["code"] = graphQLErrorCodeConflict
	case errors.As(err, &preconditionErr):
		gqlErr.Extensions["code"] = graphQLErrorCodeFailed
	case errors.As(err, &notFoundErr):
		gqlErr.Extensions["code"] = graphQLErrorCodeNotFound
	case isUnauthenticatedError(err):
		gqlErr.Extensions["code"] = graphQLErrorCodeUnauthenticated
	case isNotFoundError(err):
		gqlErr.Extensions["code"] = graphQLErrorCodeNotFound
	case isFailedPreconditionError(err):
		gqlErr.Extensions["code"] = graphQLErrorCodeFailed
	default:
		gqlErr.Extensions["code"] = graphQLErrorCodeInternal
	}
	return gqlErr
}

func isUnauthenticatedError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "authorization") ||
		strings.Contains(msg, "invalid authorization") ||
		strings.Contains(msg, "session")
}

func isNotFoundError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found")
}

func isFailedPreconditionError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "inactive") ||
		strings.Contains(msg, "mismatch") ||
		strings.Contains(msg, "bootstrap failed")
}
