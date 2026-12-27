package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type GoogleClaims struct {
	Sub, Email, Name string
	EmailVerified    bool
}

// ExchangeFunc trades an auth code (+ PKCE verifier) for verified Google claims.
// It is the one seam tests replace.
type ExchangeFunc func(ctx context.Context, code, verifier string) (GoogleClaims, error)

func NewGoogle(clientID, secret, redirectURL string) (*oauth2.Config, ExchangeFunc) {
	cfg := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: secret,
		Endpoint:     google.Endpoint,
		RedirectURL:  redirectURL,
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
	// No network call here: keys are fetched lazily on first verify.
	hc := &http.Client{Timeout: 10 * time.Second}
	verifier := oidc.NewVerifier(
		"https://accounts.google.com",
		oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), hc), "https://www.googleapis.com/oauth2/v3/certs"),
		&oidc.Config{ClientID: clientID},
	)

	return cfg, func(ctx context.Context, code, pkce string) (GoogleClaims, error) {
		ctx = oidc.ClientContext(ctx, hc)
		tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(pkce))
		if err != nil {
			return GoogleClaims{}, err
		}

		raw, _ := tok.Extra("id_token").(string)
		if raw == "" {
			return GoogleClaims{}, errors.New("no id_token in token response")
		}

		idTok, err := verifier.Verify(ctx, raw)
		if err != nil {
			return GoogleClaims{}, err
		}

		var c struct {
			Sub           string `json:"sub"`
			Email         string `json:"email"`
			EmailVerified bool   `json:"email_verified"`
			Name          string `json:"name"`
		}
		if err := idTok.Claims(&c); err != nil {
			return GoogleClaims{}, err
		}

		return GoogleClaims{
			Sub:           c.Sub,
			Email:         c.Email,
			Name:          c.Name,
			EmailVerified: c.EmailVerified,
		}, nil
	}
}
