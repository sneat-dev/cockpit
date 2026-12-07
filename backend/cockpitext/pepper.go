package cockpitext

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"github.com/sneat-dev/cockpit/backend/const4cockpit"
)

// MachineCredentialPepperFromEnv decodes COCKPIT_MACHINE_CREDENTIAL_PEPPER
// (standard base64, at least 32 bytes), following workbench/machine_auth_pepper.go.
func MachineCredentialPepperFromEnv(lookup func(string) string) []byte {
	raw := strings.TrimSpace(lookup(const4cockpit.EnvMachineCredentialPepper))
	if raw == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(decoded) < sha256.Size {
		return nil
	}
	return decoded
}
