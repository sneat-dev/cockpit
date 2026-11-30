// Package dal4console defines dalgo keys and typed persistence helpers for Console.
package dal4console

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/console/backend/const4console"
)

// OwnerScopedMachineKey returns the deterministic Firestore document ID for a
// machine owned by ownerUserID. Two users connecting the same hardware machine
// ID receive distinct keys (console-ingest#req:reconnect-rotates).
func OwnerScopedMachineKey(ownerUserID, machineID string) string {
	sum := sha256.Sum256([]byte(ownerUserID))
	return hex.EncodeToString(sum[:16]) + "_" + machineID
}

// NewGlobalExtensionKey returns ext/console, the extension's global placement root.
func NewGlobalExtensionKey() *record.Key {
	return record.NewKeyWithID(const4console.ExtCollection, string(const4console.ExtensionID))
}

// NewSpaceModuleKey returns spaces/{spaceID}/ext/console.
func NewSpaceModuleKey(spaceID string) *record.Key {
	spaceKey := record.NewKeyWithID(const4console.SpacesCollection, spaceID)
	return record.NewKeyWithParentAndID(spaceKey, const4console.ExtCollection, string(const4console.ExtensionID))
}

// NewMachineKey returns spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}.
func NewMachineKey(personalSpaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(personalSpaceID), const4console.MachinesCollection, machineKeyID)
}

// NewLatestSnapshotKey returns spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}/snapshots/latest.
func NewLatestSnapshotKey(personalSpaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewMachineKey(personalSpaceID, machineKeyID), const4console.SnapshotsCollection, const4console.LatestSnapshotID)
}

// NewSnapshotHistoryKey returns spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}/console_snapshot_history/{historyID}.
func NewSnapshotHistoryKey(personalSpaceID, machineKeyID, historyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewMachineKey(personalSpaceID, machineKeyID), const4console.SnapshotHistoryCollection, historyID)
}

// NewShareKey returns spaces/{spaceID}/ext/console/shares/{machineKeyID}.
func NewShareKey(spaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(spaceID), const4console.SharesCollection, machineKeyID)
}

// NewAuditEventKey returns spaces/{spaceID}/ext/console/audit/{eventID}.
func NewAuditEventKey(spaceID, eventID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(spaceID), const4console.AuditCollection, eventID)
}

// NewGrantKey returns ext/console/console_grants/{deviceCodeDigest}.
func NewGrantKey(deviceCodeDigest string) *record.Key {
	return record.NewKeyWithParentAndID(NewGlobalExtensionKey(), const4console.GrantsCollection, deviceCodeDigest)
}

// NewCredentialKey returns ext/console/console_credentials/{credentialDigest}.
func NewCredentialKey(credentialDigest string) *record.Key {
	return record.NewKeyWithParentAndID(NewGlobalExtensionKey(), const4console.CredentialsCollection, credentialDigest)
}

// GrantsCollectionRef returns the ext/console/console_grants collection reference.
func GrantsCollectionRef() dal.CollectionRef {
	return dal.NewCollectionRef(const4console.GrantsCollection, "", NewGlobalExtensionKey())
}

// CredentialsCollectionRef returns the ext/console/console_credentials collection reference.
func CredentialsCollectionRef() dal.CollectionRef {
	return dal.NewCollectionRef(const4console.CredentialsCollection, "", NewGlobalExtensionKey())
}

// SnapshotHistoryCollectionRef returns the history subcollection under a machine.
func SnapshotHistoryCollectionRef(personalSpaceID, machineKeyID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4console.SnapshotHistoryCollection, "", NewMachineKey(personalSpaceID, machineKeyID))
}

// AuditCollectionRef returns the audit subcollection under a space's Console module record.
func AuditCollectionRef(spaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4console.AuditCollection, "", NewSpaceModuleKey(spaceID))
}

// MachinesCollectionRef returns the machines subcollection under a personal space's Console module record.
func MachinesCollectionRef(personalSpaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4console.MachinesCollection, "", NewSpaceModuleKey(personalSpaceID))
}

// SharesCollectionRef returns the shares subcollection under a space's Console module record.
func SharesCollectionRef(spaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4console.SharesCollection, "", NewSpaceModuleKey(spaceID))
}
