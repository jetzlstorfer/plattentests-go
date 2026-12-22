package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/kelseyhightower/envconfig"
	"github.com/zmb3/spotify/v2"
	"golang.org/x/oauth2"

	spotifyauth "github.com/zmb3/spotify/v2/auth"
)

// Port is the local callback server port used for interactive token setup.
const Port = "8081"

// RedirectURI is the OAuth redirect URI registered in Spotify Developer settings.
const RedirectURI = "http://127.0.0.1:" + Port + "/callback"

const (
	maxRetryAttempts = 4
	retryBaseDelay   = 2 * time.Second
)

// SpotifyAuthenticator performs Spotify OAuth flows for playlist scopes.
var SpotifyAuthenticator = spotifyauth.New(spotifyauth.WithRedirectURL(RedirectURI), spotifyauth.WithScopes(spotifyauth.ScopePlaylistModifyPrivate, spotifyauth.ScopePlaylistModifyPublic))

// ErrSpotifyReauthorizationRequired indicates that Spotify rejected the stored refresh token.
var ErrSpotifyReauthorizationRequired = errors.New("spotify authorization must be renewed")

type configuration struct {
	TokenFile       string `envconfig:"TOKEN_FILE" required:"true"`
	AzAccountName   string `envconfig:"AZ_ACCOUNT" required:"true"`
	AzAccountKey    string `envconfig:"AZ_KEY" required:"true"`
	AzContainerName string `envconfig:"AZ_CONTAINER" required:"true"`
}

func loadConfig() (configuration, error) {
	var config configuration
	if err := envconfig.Process("", &config); err != nil {
		return configuration{}, fmt.Errorf("load auth config: %w", err)
	}
	return config, nil
}

// ValidateConfig reports whether the token storage settings are present.
func ValidateConfig() error {
	_, err := loadConfig()
	return err
}

// VerifyLogin downloads the persisted token, refreshes it if needed, uploads it back, and returns an authenticated Spotify client.
func VerifyLogin(ctx context.Context) (spotify.Client, error) {
	config, err := loadConfig()
	if err != nil {
		return spotify.Client{}, err
	}

	slog.InfoContext(ctx, "connecting to Azure to download token")
	buff, err := downloadToken(ctx, config)
	if err != nil {
		return spotify.Client{}, fmt.Errorf("download token from Azure: %w", err)
	}

	slog.InfoContext(ctx, "token downloaded from Azure")
	token := new(oauth2.Token)
	if err := json.Unmarshal(buff, token); err != nil {
		return spotify.Client{}, fmt.Errorf("unmarshal token: %w", err)
	}

	// The oauth2 client refreshes an expired token automatically, so compare
	// the client's token with the stored one to detect a refresh.
	slog.InfoContext(ctx, "creating Spotify authenticator")
	httpClient := spotifyauth.New().Client(ctx, token)
	// Retry rate-limited (429) requests after Spotify's Retry-After delay instead of failing the lookup.
	client := spotify.New(httpClient, spotify.WithRetry(true))

	slog.InfoContext(ctx, "retrieving Spotify client token")
	var newToken *oauth2.Token
	err = retry(ctx, "temporary Spotify OAuth error; retrying", isRetryableOAuthError, linearDelay, func() error {
		var tokenErr error
		newToken, tokenErr = client.Token()
		return tokenErr
	})
	if err != nil {
		return spotify.Client{}, tokenRefreshError(err)
	}
	if newToken.AccessToken != token.AccessToken {
		slog.InfoContext(ctx, "refreshed Spotify token; saving it")
	}

	persistedToken, err := json.Marshal(newToken)
	if err != nil {
		return spotify.Client{}, fmt.Errorf("marshal refreshed token: %w", err)
	}
	if err := uploadToken(ctx, config, persistedToken); err != nil {
		return spotify.Client{}, fmt.Errorf("upload token to Azure: %w", err)
	}
	slog.InfoContext(ctx, "token uploaded")

	user, err := client.CurrentUser(ctx)
	if err != nil {
		return spotify.Client{}, fmt.Errorf("identify current user: %w", err)
	}
	slog.InfoContext(ctx, "authenticated Spotify user", "user_id", user.ID)

	return *client, nil
}

func tokenRefreshError(err error) error {
	var oauthErr *oauth2.RetrieveError
	if errors.As(err, &oauthErr) && oauthErr.ErrorCode == "invalid_grant" {
		return fmt.Errorf("retrieve token from client: %w: %w", ErrSpotifyReauthorizationRequired, err)
	}
	return fmt.Errorf("retrieve token from client: %w", err)
}

// SaveToken writes token to the local TOKEN_FILE with owner-only permissions
// and uploads it to the private token blob used by the worker.
func SaveToken(ctx context.Context, token *oauth2.Token) error {
	config, err := loadConfig()
	if err != nil {
		return err
	}

	data, err := json.Marshal(token)
	if err != nil {
		return fmt.Errorf("marshal token: %w", err)
	}
	if err := os.WriteFile(config.TokenFile, data, 0o600); err != nil {
		return fmt.Errorf("write token file: %w", err)
	}
	if err := uploadToken(ctx, config, data); err != nil {
		return fmt.Errorf("upload token to Azure: %w", err)
	}
	slog.InfoContext(ctx, "token uploaded", "token_file", config.TokenFile)
	return nil
}

func newTokenBlobClient(config configuration) (*azblob.Client, error) {
	serviceURL := fmt.Sprintf("https://%s.blob.core.windows.net/", config.AzAccountName)
	cred, err := azblob.NewSharedKeyCredential(config.AzAccountName, config.AzAccountKey)
	if err != nil {
		return nil, fmt.Errorf("create Azure Storage credential: %w", err)
	}
	client, err := azblob.NewClientWithSharedKeyCredential(serviceURL, cred, nil)
	if err != nil {
		return nil, fmt.Errorf("create Azure Blob client: %w", err)
	}
	return client, nil
}

func downloadToken(ctx context.Context, config configuration) ([]byte, error) {
	client, err := newTokenBlobClient(config)
	if err != nil {
		return nil, err
	}

	var blobData []byte
	err = retry(ctx, "temporary Azure Blob error while downloading token; retrying", isRetryableAzureBlobError, exponentialDelay, func() error {
		response, err := client.DownloadStream(ctx, config.AzContainerName, config.TokenFile, nil)
		if err != nil {
			return err
		}
		defer func() {
			if closeErr := response.Body.Close(); closeErr != nil {
				slog.WarnContext(ctx, "failed closing blob download response body", "error", closeErr)
			}
		}()
		blobData, err = io.ReadAll(response.Body)
		return err
	})
	if err != nil {
		return nil, err
	}
	return blobData, nil
}

func uploadToken(ctx context.Context, config configuration, data []byte) error {
	client, err := newTokenBlobClient(config)
	if err != nil {
		return err
	}

	return retry(ctx, "temporary Azure Blob error while uploading token; retrying", isRetryableAzureBlobError, exponentialDelay, func() error {
		_, err := client.UploadStream(ctx, config.AzContainerName, config.TokenFile, bytes.NewReader(data), nil)
		return err
	})
}

// retry runs operation up to maxRetryAttempts times while retryable reports
// a transient error, waiting between attempts unless ctx is cancelled.
func retry(ctx context.Context, message string, retryable func(error) bool, delay func(attempt int) time.Duration, operation func() error) error {
	for attempt := 1; ; attempt++ {
		err := operation()
		if err == nil {
			return nil
		}
		if !retryable(err) || attempt == maxRetryAttempts {
			return err
		}

		wait := delay(attempt)
		slog.WarnContext(ctx, message,
			"attempt", attempt,
			"max_attempts", maxRetryAttempts,
			"error", err,
			"retry_delay", wait,
		)
		if waitErr := sleepContext(ctx, wait); waitErr != nil {
			return errors.Join(err, waitErr)
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func linearDelay(attempt int) time.Duration {
	return time.Duration(attempt) * retryBaseDelay
}

func exponentialDelay(attempt int) time.Duration {
	return retryDelay(attempt, retryBaseDelay)
}

func isRetryableOAuthError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "temporarily_unavailable") ||
		strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "server error")
}

func isRetryableAzureBlobError(err error) bool {
	if err == nil {
		return false
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "temporary failure in name resolution") ||
		strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "connection reset")
}

func retryDelay(attempt int, baseDelay time.Duration) time.Duration {
	const maxDelay = 30 * time.Second
	// Exponential backoff: baseDelay * 2^(attempt-1), capped to avoid unbounded waits.
	delay := baseDelay * time.Duration(1<<(attempt-1))
	if delay > maxDelay {
		return maxDelay
	}
	return delay
}
