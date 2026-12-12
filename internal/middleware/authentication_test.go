package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gowizzard/mobyspulse/internal/middleware"
)

func TestCredentialsFromEnv(t *testing.T) {

	tests := []struct {
		name        string
		environment map[string]string
		expected    *middleware.Credentials
		err         error
	}{
		{
			name:        "BOTH_VARIABLES",
			environment: map[string]string{"BASIC_AUTH_USERNAME": "moby", "BASIC_AUTH_PASSWORD": "pulse"},
			expected:    &middleware.Credentials{Username: "moby", Password: "pulse"},
		},
		{
			name:        "NO_VARIABLES",
			environment: map[string]string{},
		},
		{
			name:        "USERNAME_ONLY",
			environment: map[string]string{"BASIC_AUTH_USERNAME": "moby"},
			err:         middleware.ErrIncompleteCredentials,
		},
		{
			name:        "PASSWORD_ONLY",
			environment: map[string]string{"BASIC_AUTH_PASSWORD": "pulse"},
			err:         middleware.ErrIncompleteCredentials,
		},
		{
			name:        "EMPTY_PASSWORD",
			environment: map[string]string{"BASIC_AUTH_USERNAME": "moby", "BASIC_AUTH_PASSWORD": ""},
			err:         middleware.ErrIncompleteCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			for key, value := range tt.environment {
				t.Setenv(key, value)
			}

			credentials, err := middleware.CredentialsFromEnv()
			if !errors.Is(err, tt.err) {
				t.Fatalf("got error %v, want %v", err, tt.err)
			}

			switch {
			case tt.expected == nil && credentials != nil:
				t.Errorf("got %+v, want nil", credentials)
			case tt.expected != nil && (credentials == nil || *credentials != *tt.expected):
				t.Errorf("got %+v, want %+v", credentials, tt.expected)
			}

		})
	}

}

func TestAuthentication(t *testing.T) {

	credentials := &middleware.Credentials{Username: "moby", Password: "pulse"}

	tests := []struct {
		name        string
		credentials *middleware.Credentials
		username    string
		password    string
		anonymous   bool
		expected    int
	}{
		{name: "AUTHENTICATION_SUCCESS", credentials: credentials, username: "moby", password: "pulse", expected: http.StatusOK},
		{name: "WRONG_PASSWORD", credentials: credentials, username: "moby", password: "pulse1", expected: http.StatusUnauthorized},
		{name: "WRONG_USERNAME", credentials: credentials, username: "moby1", password: "pulse", expected: http.StatusUnauthorized},
		{name: "EMPTY_CREDENTIALS", credentials: credentials, expected: http.StatusUnauthorized},
		{name: "MISSING_HEADER", credentials: credentials, anonymous: true, expected: http.StatusUnauthorized},
		{name: "NO_AUTHENTICATION", anonymous: true, expected: http.StatusOK},
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil)
			if !tt.anonymous {
				request.SetBasicAuth(tt.username, tt.password)
			}

			recorder := httptest.NewRecorder()
			middleware.Authentication(tt.credentials)(next).ServeHTTP(recorder, request)

			if recorder.Code != tt.expected {
				t.Errorf("got status %d, want %d", recorder.Code, tt.expected)
			}

			challenge := recorder.Header().Get("WWW-Authenticate")
			if tt.expected == http.StatusUnauthorized && challenge == "" {
				t.Error("missing WWW-Authenticate header")
			}

		})
	}

}
