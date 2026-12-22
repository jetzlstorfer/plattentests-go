package auth

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestTokenRefreshError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"revoked refresh token", &oauth2.RetrieveError{ErrorCode: "invalid_grant"}, true},
		{"wrapped invalid grant", fmt.Errorf("refresh: %w", &oauth2.RetrieveError{ErrorCode: "invalid_grant"}), true},
		{"invalid client", &oauth2.RetrieveError{ErrorCode: "invalid_client"}, false},
		{"network failure", errors.New("connection reset"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tokenRefreshError(tt.err)
			if errors.Is(got, ErrSpotifyReauthorizationRequired) != tt.want {
				t.Fatalf("tokenRefreshError(%v) = %v, reauthorization = %t", tt.err, got, tt.want)
			}
			if !errors.Is(got, tt.err) {
				t.Fatalf("tokenRefreshError(%v) did not preserve the underlying error", tt.err)
			}
		})
	}
}

func TestIsRetryableOAuthError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil error is not retryable", nil, false},
		{"temporarily_unavailable is retryable", errors.New("oauth2: \"temporarily_unavailable\""), true},
		{"timeout is retryable", errors.New("net/http: request canceled (Client.Timeout exceeded)"), true},
		{"connection reset is retryable", errors.New("read tcp: connection reset by peer"), true},
		{"server error is retryable", errors.New("oauth2: server error"), true},
		{"uppercase Timeout is retryable (case-insensitive)", errors.New("Timeout while contacting Spotify"), true},
		{"invalid_grant is not retryable", errors.New("oauth2: \"invalid_grant\""), false},
		{"unauthorized is not retryable", errors.New("401 unauthorized"), false},
		{"empty message is not retryable", errors.New(""), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRetryableOAuthError(tt.err); got != tt.want {
				t.Errorf("isRetryableOAuthError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestIsRetryableAzureBlobError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil error is not retryable", nil, false},
		{"dns no such host is retryable", errors.New("dial tcp: lookup storage.blob.core.windows.net: no such host"), true},
		{"temporary dns failure is retryable", errors.New("lookup storage: temporary failure in name resolution"), true},
		{"timeout is retryable", errors.New("context deadline exceeded (Client.Timeout exceeded while awaiting headers)"), true},
		{"connection reset is retryable", errors.New("read tcp: connection reset by peer"), true},
		{"auth error is not retryable", errors.New("authentication failed"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRetryableAzureBlobError(tt.err); got != tt.want {
				t.Errorf("isRetryableAzureBlobError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestRetryDelay(t *testing.T) {
	tests := []struct {
		name      string
		attempt   int
		baseDelay time.Duration
		want      time.Duration
	}{
		{"first attempt uses base delay", 1, 2 * time.Second, 2 * time.Second},
		{"second attempt doubles delay", 2, 2 * time.Second, 4 * time.Second},
		{"third attempt doubles again", 3, 2 * time.Second, 8 * time.Second},
		{"delay capped at 30 seconds", 5, 2 * time.Second, 30 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := retryDelay(tt.attempt, tt.baseDelay); got != tt.want {
				t.Errorf("retryDelay(%d, %s) = %s, want %s", tt.attempt, tt.baseDelay, got, tt.want)
			}
		})
	}
}

func TestRetryStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	calls := 0
	transient := errors.New("connection reset by peer")
	err := retry(ctx, "retrying", isRetryableAzureBlobError, func(int) time.Duration { return time.Hour }, func() error {
		calls++
		return transient
	})

	if calls != 1 {
		t.Fatalf("operation calls = %d, want 1", calls)
	}
	if !errors.Is(err, transient) || !errors.Is(err, context.Canceled) {
		t.Fatalf("retry error = %v, want transient error joined with context.Canceled", err)
	}
}

func TestRetryRetriesTransientErrors(t *testing.T) {
	calls := 0
	err := retry(context.Background(), "retrying", isRetryableAzureBlobError, func(int) time.Duration { return 0 }, func() error {
		calls++
		if calls < 3 {
			return errors.New("i/o timeout")
		}
		return nil
	})

	if err != nil {
		t.Fatalf("retry error = %v, want nil", err)
	}
	if calls != 3 {
		t.Fatalf("operation calls = %d, want 3", calls)
	}
}
