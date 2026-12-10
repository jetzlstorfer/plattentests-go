package main

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	myauth "github.com/jetzlstorfer/plattentests-go/internal/auth"
	"github.com/jetzlstorfer/plattentests-go/internal/observability"
	"github.com/zmb3/spotify/v2"
)

func main() {
	observability.ConfigureLogging("plattentests-token")

	if err := myauth.ValidateConfig(); err != nil {
		slog.Error("failed to load token configuration", "error", err)
		os.Exit(1)
	}

	state := rand.Text()
	users := make(chan string, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", completeAuth(state, users))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		slog.InfoContext(r.Context(), "token manager request", "path", r.URL.Path)
	})
	go func() {
		if err := http.ListenAndServe(":"+myauth.Port, mux); err != nil {
			slog.Error("token callback server failed", "error", err)
			os.Exit(1)
		}
	}()

	slog.Info("visit the Spotify login page", "url", myauth.SpotifyAuthenticator.AuthURL(state))

	userID := <-users
	fmt.Println("You are logged in as:", userID)
	slog.Info("authenticated Spotify user", "user_id", userID)
}

func completeAuth(state string, users chan<- string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := myauth.SpotifyAuthenticator.Token(r.Context(), state, r)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to complete Spotify authorization", "error", err)
			http.Error(w, "Couldn't get token", http.StatusForbidden)
			return
		}

		if err := myauth.SaveToken(r.Context(), token); err != nil {
			slog.ErrorContext(r.Context(), "could not save token", "error", err)
			http.Error(w, "Could not save token", http.StatusInternalServerError)
			return
		}

		client := spotify.New(myauth.SpotifyAuthenticator.Client(r.Context(), token))
		user, err := client.CurrentUser(r.Context())
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to retrieve Spotify user", "error", err)
			http.Error(w, "Token saved, but the Spotify user could not be retrieved", http.StatusBadGateway)
			return
		}

		_, _ = fmt.Fprintf(w, "Login Completed!\nYou are now logged in as %s", user.ID)
		select {
		case users <- user.ID:
		default:
		}
	}
}
