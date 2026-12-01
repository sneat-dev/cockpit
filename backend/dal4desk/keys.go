// Package dal4desk defines dalgo keys and typed persistence helpers for Desk.
package dal4desk

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/desk/backend/const4desk"
)

// OwnerScopedMachineKey returns the deterministic Firestore document ID for a
// machine owned by ownerUserID. Two users connecting the same hardware machine
// ID receive distinct keys (desk-ingest#req:reconnect-rotates).
func OwnerScopedMachineKey(ownerUserID, machineID string) string {
	sum := sha256.Sum256([]byte(ownerUserID))
	return hex.EncodeToString(sum[:16]) + "_" + machineID
}

// NewGlobalExtensionKey returns ext/desk, the extension's global placement root.
func NewGlobalExtensionKey() *record.Key {
	return record.NewKeyWithID(const4desk.ExtCollection, string(const4desk.ExtensionID))
}

// NewSpaceModuleKey returns spaces/{spaceID}/ext/desk.
func NewSpaceModuleKey(spaceID string) *record.Key {
	spaceKey := record.NewKeyWithID(const4desk.SpacesCollection, spaceID)
	return record.NewKeyWithParentAndID(spaceKey, const4desk.ExtCollection, string(const4desk.ExtensionID))
}

// NewMachineKey returns spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}.
func NewMachineKey(personalSpaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(personalSpaceID), const4desk.MachinesCollection, machineKeyID)
}

// NewLatestSnapshotKey returns spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}/snapshots/latest.
func NewLatestSnapshotKey(personalSpaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewMachineKey(personalSpaceID, machineKeyID), const4desk.SnapshotsCollection, const4desk.LatestSnapshotID)
}

// NewSnapshotHistoryKey returns spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}/desk_snapshot_history/{historyID}.
func NewSnapshotHistoryKey(personalSpaceID, machineKeyID, historyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewMachineKey(personalSpaceID, machineKeyID), const4desk.SnapshotHistoryCollection, historyID)
}

// NewShareKey returns spaces/{spaceID}/ext/desk/shares/{machineKeyID}.
func NewShareKey(spaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(spaceID), const4desk.SharesCollection, machineKeyID)
}

// NewAuditEventKey returns spaces/{spaceID}/ext/desk/audit/{eventID}.
func NewAuditEventKey(spaceID, eventID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(spaceID), const4desk.AuditCollection, eventID)
}

// NewGrantKey returns ext/desk/desk_grants/{deviceCodeDigest}.
func NewGrantKey(deviceCodeDigest string) *record.Key {
	return record.NewKeyWithParentAndID(NewGlobalExtensionKey(), const4desk.GrantsCollection, deviceCodeDigest)
}

// NewCredentialKey returns ext/desk/desk_credentials/{credentialDigest}.
func NewCredentialKey(credentialDigest string) *record.Key {
	return record.NewKeyWithParentAndID(NewGlobalExtensionKey(), const4desk.CredentialsCollection, credentialDigest)
}

// GrantsCollectionRef returns the ext/desk/desk_grants collection reference.
func GrantsCollectionRef() dal.CollectionRef {
	return dal.NewCollectionRef(const4desk.GrantsCollection, "", NewGlobalExtensionKey())
}

// CredentialsCollectionRef returns the ext/desk/desk_credentials collection reference.
func CredentialsCollectionRef() dal.CollectionRef {
	return dal.NewCollectionRef(const4desk.CredentialsCollection, "", NewGlobalExtensionKey())
}

// SnapshotHistoryCollectionRef returns the history subcollection under a machine.
func SnapshotHistoryCollectionRef(personalSpaceID, machineKeyID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4desk.SnapshotHistoryCollection, "", NewMachineKey(personalSpaceID, machineKeyID))
}

// AuditCollectionRef returns the audit subcollection under a space's Desk module record.
func AuditCollectionRef(spaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4desk.AuditCollection, "", NewSpaceModuleKey(spaceID))
}

// MachinesCollectionRef returns the machines subcollection under a personal space's Desk module record.
func MachinesCollectionRef(personalSpaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4desk.MachinesCollection, "", NewSpaceModuleKey(personalSpaceID))
}

// SharesCollectionRef returns the shares subcollection under a space's Desk module record.
func SharesCollectionRef(spaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4desk.SharesCollection, "", NewSpaceModuleKey(spaceID))
}
