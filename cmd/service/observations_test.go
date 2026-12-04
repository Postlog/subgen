package main

import (
	"errors"
	"net/http"
	"testing"

	"github.com/ogen-go/ogen/middleware"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/oas"
)

func TestInvalidatePanelObservations(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, operation, method string
		invalidates             bool
	}{
		{"profile_grant", oas.GrantConfigAccessOperation, http.MethodPost, true},
		{"future_binding_write", "UpdateProfileBindings", http.MethodPatch, true},
		{"directory", oas.UsersGetOperation, http.MethodGet, false},
		{"read_only_probe", oas.ProviderCheckOperation, http.MethodPost, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			called := false
			invalidated := false
			nextErr := errors.New("possible partial result")
			hook := invalidatePanelObservations(func() {
				require.True(t, called)

				invalidated = true
			})
			_, err := hook(middleware.Request{OperationName: tc.operation, Raw: &http.Request{Method: tc.method}}, func(middleware.Request) (middleware.Response, error) {
				called = true
				return middleware.Response{}, nextErr
			})
			require.ErrorIs(t, err, nextErr)
			require.Equal(t, tc.invalidates, invalidated)
		})
	}
}
