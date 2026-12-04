package main

import (
	"net/http"

	"github.com/ogen-go/ogen/middleware"

	"github.com/postlog/subgen/internal/oas"
)

// A write can partially change panel bindings even when the response is an error.
// New management mutations inherit invalidation, including writes from the config editor.
func invalidatePanelObservations(invalidate func()) oas.Middleware {
	return func(req middleware.Request, next middleware.Next) (middleware.Response, error) {
		switch req.OperationName {
		case oas.ProviderCheckOperation, oas.LoginOperation, oas.LogoutOperation:
			return next(req)
		}

		switch req.Raw.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			defer invalidate()
		}

		return next(req)
	}
}
