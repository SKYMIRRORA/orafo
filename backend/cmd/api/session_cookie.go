package main

import (
	"errors"
	"strconv"
	"strings"
)

func sessionCookieSecureSetting(value string) (bool, error) {
	if strings.TrimSpace(value) == "" {
		return false, nil // Preserve existing local HTTP development logins.
	}
	secure, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		// Do not echo an environment value into startup logs.
		return false, errors.New("ORAFO_COOKIE_SECURE must be a boolean")
	}
	return secure, nil
}
