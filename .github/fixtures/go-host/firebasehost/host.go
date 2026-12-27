// Package firebasehost supplies the private host boundary for public CI only.
// Tests inject their own verifiers. Unexpected authentication must fail closed.
package firebasehost

import (
	"context"
	"errors"

	"firebase.google.com/go/v4/auth"
)

type TokenStrProvider func() (string, error)

func GetFirebaseProjectID() string { return "demo-cockpit" }

func NewFirebaseAuthToken(context.Context, TokenStrProvider, bool) (*auth.Token, error) {
	return nil, errors.New("Firebase authentication unavailable in the CI host")
}
