package consoleext

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"github.com/sneat-co/console/backend/const4console"
)

// MachineCredentialPepperFromEnv decodes CONSOLE_MACHINE_CREDENTIAL_PEPPER
// (standard base64, at least 32 bytes), following workbench/machine_auth_pepper.go.
func MachineCredentialPepperFromEnv(lookup func(string) string) []byte {
	raw := strings.TrimSpace(lookup(const4console.EnvMachineCredentialPepper))
	if raw == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(decoded) < sha256.Size {
		return nil
	}
	return decoded
}
