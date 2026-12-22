package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jetzlstorfer/plattentests-go/internal/auth"
)

func TestPlaylistFailureMessage(t *testing.T) {
	reauth := fmt.Errorf("spotify login failed: %w", auth.ErrSpotifyReauthorizationRequired)
	if got := playlistFailureMessage(reauth); got != "Spotify authorization expired or was revoked. The administrator must reconnect Spotify before retrying." {
		t.Errorf("reauthorization message = %q", got)
	}
	if got := playlistFailureMessage(errors.New("Spotify unavailable")); got != "Playlist creation failed. Please try again later." {
		t.Errorf("generic failure message = %q", got)
	}
}
