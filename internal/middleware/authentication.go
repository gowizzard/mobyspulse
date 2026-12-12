// Package middleware is to define the different middleware for the http server.
package middleware

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
)

const (
	usernameVariable = "BASIC_AUTH_USERNAME"
	passwordVariable = "BASIC_AUTH_PASSWORD"
)

// ErrIncompleteCredentials is returned when only one of the basic auth environment variables is set or one is empty.
var ErrIncompleteCredentials = errors.New(usernameVariable + " and " + passwordVariable + " must both be set and not empty")

// Credentials is to define the configuration for the basic auth.
type Credentials struct {
	Username string
	Password string
}

// CredentialsFromEnv reads the basic auth credentials from the environment. It returns nil if neither variable is
// set, which disables the authentication.
func CredentialsFromEnv() (*Credentials, error) {

	username, hasUsername := os.LookupEnv(usernameVariable)
	password, hasPassword := os.LookupEnv(passwordVariable)

	if !hasUsername && !hasPassword {
		return nil, nil
	}

	if username == "" || password == "" {
		return nil, ErrIncompleteCredentials
	}

	return &Credentials{Username: username, Password: password}, nil

}

// Authentication is to authenticate the request with basic auth. If the credentials are nil, then the request will be
// passed to the next handler.
func Authentication(credentials *Credentials) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {

		if credentials == nil {
			return next
		}

		expectedUsername := sha256.Sum256([]byte(credentials.Username))
		expectedPassword := sha256.Sum256([]byte(credentials.Password))

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			username, password, _ := r.BasicAuth()

			givenUsername := sha256.Sum256([]byte(username))
			givenPassword := sha256.Sum256([]byte(password))

			usernameMatch := subtle.ConstantTimeCompare(givenUsername[:], expectedUsername[:])
			passwordMatch := subtle.ConstantTimeCompare(givenPassword[:], expectedPassword[:])

			if usernameMatch&passwordMatch != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="Restricted", charset="UTF-8"`)
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)

		})

	}
}
