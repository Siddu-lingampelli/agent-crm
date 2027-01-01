package httpserver

import (
	"crm.local/internal/jsonutil"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/service"
	"errors"
	"net/http"
	"strconv"
)

func parseLimitOffset(w http.ResponseWriter, r *http.Request) (limit, offset int, ok bool) {
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			jsonutil.Error(w, http.StatusBadRequest, "validation_failed", "invalid limit parameter")
			return 0, 0, false
		}
		limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			jsonutil.Error(w, http.StatusBadRequest, "validation_failed", "invalid offset parameter")
			return 0, 0, false
		}
		offset = n
	}
	return limit, offset, true
}

func writeKnownServiceError(w http.ResponseWriter, err error) bool {
	var validation *repository.ValidationError
	if errors.As(err, &validation) {
		jsonutil.Error(w, 400, "validation_failed", validation.Error())
		return true
	}
	switch {
	case errors.Is(err, service.ErrNotConfigured):
		jsonutil.Error(w, http.StatusNotImplemented, "not_configured", err.Error())
		return true
	case errors.Is(err, permissions.ErrScopeDenied), errors.Is(err, permissions.ErrNoActor), errors.Is(err, permissions.ErrNoWorkspace):
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "permission denied")
		return true
	case errors.Is(err, repository.ErrInvalidReference):
		jsonutil.Error(w, http.StatusBadRequest, "invalid_reference", repository.ErrInvalidReference.Error())
		return true
	}
	return false
}
