package facade4cockpit

import (
	"crypto/rsa"
	"math/big"
	"testing"
)

// A key that parses always signs, so an unusable one has to be placed directly.
func TestDoAppJSONStopsWithoutAToken(t *testing.T) {
	t.Parallel()
	app := newGitHubAppClient(GitHubAppConfig{}, RealClock{})
	app.privateKey = &rsa.PrivateKey{PublicKey: rsa.PublicKey{N: big.NewInt(3233), E: 17}, D: big.NewInt(413), Primes: []*big.Int{big.NewInt(61), big.NewInt(53)}}
	app.httpClient = nil // Sending a request would panic.
	if err := app.doAppJSON(t.Context(), "GET", "https://github.test", nil); err == nil {
		t.Fatal("expected a signing error")
	}
}
