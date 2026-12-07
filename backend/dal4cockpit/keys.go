// Package dal4cockpit defines dalgo keys and typed persistence helpers for Cockpit.
package dal4cockpit

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/const4cockpit"
)

// OwnerScopedMachineKey returns the deterministic Firestore document ID for a
// machine owned by ownerUserID. Two users connecting the same hardware machine
// ID receive distinct keys (cockpit-ingest#req:reconnect-rotates).
func OwnerScopedMachineKey(ownerUserID, machineID string) string {
	sum := sha256.Sum256([]byte(ownerUserID))
	return hex.EncodeToString(sum[:16]) + "_" + machineID
}

// NewGlobalExtensionKey returns ext/cockpit, the extension's global placement root.
func NewGlobalExtensionKey() *record.Key {
	return record.NewKeyWithID(const4cockpit.ExtCollection, string(const4cockpit.ExtensionID))
}

// NewSpaceModuleKey returns spaces/{spaceID}/ext/cockpit.
func NewSpaceModuleKey(spaceID string) *record.Key {
	spaceKey := record.NewKeyWithID(const4cockpit.SpacesCollection, spaceID)
	return record.NewKeyWithParentAndID(spaceKey, const4cockpit.ExtCollection, string(const4cockpit.ExtensionID))
}

// NewMachineKey returns spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}.
func NewMachineKey(personalSpaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(personalSpaceID), const4cockpit.MachinesCollection, machineKeyID)
}

// NewLatestSnapshotKey returns spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}/snapshots/latest.
func NewLatestSnapshotKey(personalSpaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewMachineKey(personalSpaceID, machineKeyID), const4cockpit.SnapshotsCollection, const4cockpit.LatestSnapshotID)
}

// NewSnapshotHistoryKey returns spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}/cockpit_snapshot_history/{historyID}.
func NewSnapshotHistoryKey(personalSpaceID, machineKeyID, historyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewMachineKey(personalSpaceID, machineKeyID), const4cockpit.SnapshotHistoryCollection, historyID)
}

// NewShareKey returns spaces/{spaceID}/ext/cockpit/shares/{machineKeyID}.
func NewShareKey(spaceID, machineKeyID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(spaceID), const4cockpit.SharesCollection, machineKeyID)
}

// NewAuditEventKey returns spaces/{spaceID}/ext/cockpit/audit/{eventID}.
func NewAuditEventKey(spaceID, eventID string) *record.Key {
	return record.NewKeyWithParentAndID(NewSpaceModuleKey(spaceID), const4cockpit.AuditCollection, eventID)
}

// NewGrantKey returns ext/cockpit/cockpit_grants/{deviceCodeDigest}.
func NewGrantKey(deviceCodeDigest string) *record.Key {
	return record.NewKeyWithParentAndID(NewGlobalExtensionKey(), const4cockpit.GrantsCollection, deviceCodeDigest)
}

// NewCredentialKey returns ext/cockpit/cockpit_credentials/{credentialDigest}.
func NewCredentialKey(credentialDigest string) *record.Key {
	return record.NewKeyWithParentAndID(NewGlobalExtensionKey(), const4cockpit.CredentialsCollection, credentialDigest)
}

// GrantsCollectionRef returns the ext/cockpit/cockpit_grants collection reference.
func GrantsCollectionRef() dal.CollectionRef {
	return dal.NewCollectionRef(const4cockpit.GrantsCollection, "", NewGlobalExtensionKey())
}

// CredentialsCollectionRef returns the ext/cockpit/cockpit_credentials collection reference.
func CredentialsCollectionRef() dal.CollectionRef {
	return dal.NewCollectionRef(const4cockpit.CredentialsCollection, "", NewGlobalExtensionKey())
}

// SnapshotHistoryCollectionRef returns the history subcollection under a machine.
func SnapshotHistoryCollectionRef(personalSpaceID, machineKeyID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4cockpit.SnapshotHistoryCollection, "", NewMachineKey(personalSpaceID, machineKeyID))
}

// AuditCollectionRef returns the audit subcollection under a space's Cockpit module record.
func AuditCollectionRef(spaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4cockpit.AuditCollection, "", NewSpaceModuleKey(spaceID))
}

// MachinesCollectionRef returns the machines subcollection under a personal space's Cockpit module record.
func MachinesCollectionRef(personalSpaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4cockpit.MachinesCollection, "", NewSpaceModuleKey(personalSpaceID))
}

// SharesCollectionRef returns the shares subcollection under a space's Cockpit module record.
func SharesCollectionRef(spaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4cockpit.SharesCollection, "", NewSpaceModuleKey(spaceID))
}
