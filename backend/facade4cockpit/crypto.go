package facade4cockpit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
)

// Digest computes the hex-encoded HMAC-SHA256 digest of value under pepper.
func Digest(pepper []byte, value string) string {
	mac := hmac.New(sha256.New, pepper)
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

// MachineDigest returns a short, non-reversible peppered digest of machineID
// safe for request logs (cockpit-ingest#req:no-content-in-logs).
func MachineDigest(pepper []byte, machineID string) string {
	if machineID == "" || len(pepper) == 0 {
		return ""
	}
	return Digest(pepper, "machine:"+machineID)[:16]
}

// GenerateDeviceCode returns at least 32 random bytes encoded as base64url.
func GenerateDeviceCode(randReader io.Reader) (string, error) {
	buf := make([]byte, const4cockpit.DeviceCodeRandomBytes)
	if _, err := io.ReadFull(randReader, buf); err != nil {
		return "", fmt.Errorf("generate device code: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// GenerateCredential returns "scc_" + base64url(32 random bytes).
func GenerateCredential(randReader io.Reader) (string, error) {
	buf := make([]byte, const4cockpit.CredentialRandomBytes)
	if _, err := io.ReadFull(randReader, buf); err != nil {
		return "", fmt.Errorf("generate credential: %w", err)
	}
	return const4cockpit.CredentialPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// GenerateUserCode generates an unbiased 8-character code from
// const4cockpit.UserCodeAlphabet formatted as XXXX-XXXX.
func GenerateUserCode(randReader io.Reader) (string, error) {
	const alphabet = const4cockpit.UserCodeAlphabet
	const alphaLen = byte(len(alphabet))
	// Largest multiple of alphaLen <= 256 for rejection sampling without modulo bias.
	const maxValid = 256 - (256 % int(alphaLen))

	var chars [const4cockpit.UserCodeLength]byte
	var one [1]byte
	for i := 0; i < const4cockpit.UserCodeLength; {
		if _, err := io.ReadFull(randReader, one[:]); err != nil {
			return "", fmt.Errorf("generate user code: %w", err)
		}
		if int(one[0]) >= maxValid {
			continue
		}
		chars[i] = alphabet[one[0]%alphaLen]
		i++
	}
	return string(chars[:4]) + "-" + string(chars[4:]), nil
}

// NormalizeUserCode canonicalizes a user code to XXXX-XXXX and validates it
// against the look-alike-free alphabet.
func NormalizeUserCode(raw string) (string, bool) {
	clean := strings.ToUpper(strings.TrimSpace(raw))
	clean = strings.ReplaceAll(clean, "-", "")
	if len(clean) != const4cockpit.UserCodeLength {
		return "", false
	}
	for i := 0; i < len(clean); i++ {
		if strings.IndexByte(const4cockpit.UserCodeAlphabet, clean[i]) < 0 {
			return "", false
		}
	}
	return clean[:4] + "-" + clean[4:], true
}

// GenerateID returns a 16-byte random hex identifier for audit events and history records.
func GenerateID(randReader io.Reader) (string, error) {
	var buf [16]byte
	if _, err := io.ReadFull(randReader, buf[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}
