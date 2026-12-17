//go:build !windows

package main

import (
	"net/http"
	"time"
)

func proxiedClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}
