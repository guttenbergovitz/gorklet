package plan

import (
	"errors"
	"net/http"

	"github.com/guttenbergovitz/gorklet/internal/origin"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// HTTPStatus maps a planning refusal to the status the server returns for it:
// 403 for policy and disabled origins, 400 for a malformed request or source path,
// 500 for anything else. The server and the golden tests both use it, so they
// cannot disagree.
func HTTPStatus(err error) int {
	switch {
	case errors.Is(err, ErrRemoteDisabled), errors.Is(err, ErrLocalDisabled),
		errors.Is(err, ErrS3Disabled), errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, origin.ErrInvalidPath), errors.Is(err, spec.ErrInvalid):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}
