package dal4cockpit

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

func getOptional[T any](ctx context.Context, getter dal.Getter, key *record.Key) (*T, bool, error) {
	data := new(T)
	rec := record.NewRecordWithData(key, data)
	if err := getter.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

// GetSpaceModule reads spaces/{spaceID}/ext/cockpit.
func GetSpaceModule(ctx context.Context, getter dal.Getter, spaceID string) (*dbo4cockpit.SpaceModuleDbo, bool, error) {
	return getOptional[dbo4cockpit.SpaceModuleDbo](ctx, getter, NewSpaceModuleKey(spaceID))
}

// SetSpaceModule writes spaces/{spaceID}/ext/cockpit.
func SetSpaceModule(ctx context.Context, setter dal.Setter, spaceID string, data *dbo4cockpit.SpaceModuleDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewSpaceModuleKey(spaceID), data))
}

// GetGrant reads cockpit_grants/{deviceCodeDigest}.
func GetGrant(ctx context.Context, getter dal.Getter, deviceCodeDigest string) (*dbo4cockpit.GrantDbo, bool, error) {
	return getOptional[dbo4cockpit.GrantDbo](ctx, getter, NewGrantKey(deviceCodeDigest))
}

// SetGrant writes cockpit_grants/{deviceCodeDigest}.
func SetGrant(ctx context.Context, setter dal.Setter, data *dbo4cockpit.GrantDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewGrantKey(data.DeviceCodeDigest), data))
}

// DeleteGrant deletes cockpit_grants/{deviceCodeDigest}.
func DeleteGrant(ctx context.Context, deleter dal.Deleter, deviceCodeDigest string) error {
	return deleter.Delete(ctx, NewGrantKey(deviceCodeDigest))
}

// FindGrantByUserCodeDigest queries ext/cockpit/cockpit_grants by user_code_digest.
func FindGrantByUserCodeDigest(ctx context.Context, qe dal.QueryExecutor, userCodeDigest string) (*dbo4cockpit.GrantDbo, bool, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("user_code_digest", dal.Equal, userCodeDigest).
		Limit(1).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(GrantsCollectionRef().Name(), reflect.String, NewGlobalExtensionKey()), new(dbo4cockpit.GrantDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = reader.Close() }()
	rec, err := reader.Next()
	if err != nil {
		if errors.Is(err, dal.ErrNoMoreRecords) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return rec.Data().(*dbo4cockpit.GrantDbo), true, nil
}

// ListGrantsDeleteBefore returns keys of grants whose delete_after <= cutoff.
func ListGrantsDeleteBefore(ctx context.Context, qe dal.QueryExecutor, cutoff time.Time) ([]*record.Key, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("delete_after", dal.LessOrEqual, cutoff.UTC()).
		SelectKeysOnly(reflect.String)
	return readAllKeys(ctx, qe, query)
}

// GetMachine reads spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}.
func GetMachine(ctx context.Context, getter dal.Getter, personalSpaceID, machineKeyID string) (*dbo4cockpit.MachineDbo, bool, error) {
	return getOptional[dbo4cockpit.MachineDbo](ctx, getter, NewMachineKey(personalSpaceID, machineKeyID))
}

// SetMachine writes spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}.
func SetMachine(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID string, data *dbo4cockpit.MachineDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewMachineKey(personalSpaceID, machineKeyID), data))
}

// DeleteMachine deletes spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}.
func DeleteMachine(ctx context.Context, deleter dal.Deleter, personalSpaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewMachineKey(personalSpaceID, machineKeyID))
}

// ListMachines returns all machine records under spaces/{personalSpaceID}/ext/cockpit/machines.
func ListMachines(ctx context.Context, qe dal.QueryExecutor, personalSpaceID string) ([]*dbo4cockpit.MachineDbo, error) {
	ref := MachinesCollectionRef(personalSpaceID)
	query := dal.NewQueryBuilder(dal.From(ref)).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(ref.Name(), reflect.String, NewSpaceModuleKey(personalSpaceID)), new(dbo4cockpit.MachineDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var machines []*dbo4cockpit.MachineDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return machines, nil
			}
			return nil, err
		}
		machines = append(machines, rec.Data().(*dbo4cockpit.MachineDbo))
	}
}

// GetShare reads spaces/{spaceID}/ext/cockpit/shares/{machineKeyID}.
func GetShare(ctx context.Context, getter dal.Getter, spaceID, machineKeyID string) (*dbo4cockpit.ShareDbo, bool, error) {
	return getOptional[dbo4cockpit.ShareDbo](ctx, getter, NewShareKey(spaceID, machineKeyID))
}

// SetShare writes spaces/{spaceID}/ext/cockpit/shares/{machineKeyID}.
func SetShare(ctx context.Context, setter dal.Setter, data *dbo4cockpit.ShareDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewShareKey(data.SpaceID, data.MachineKeyID), data))
}

// DeleteShare deletes spaces/{spaceID}/ext/cockpit/shares/{machineKeyID}.
func DeleteShare(ctx context.Context, deleter dal.Deleter, spaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewShareKey(spaceID, machineKeyID))
}

// ListShares returns all share records under spaces/{spaceID}/ext/cockpit/shares.
func ListShares(ctx context.Context, qe dal.QueryExecutor, spaceID string) ([]*dbo4cockpit.ShareDbo, error) {
	ref := SharesCollectionRef(spaceID)
	query := dal.NewQueryBuilder(dal.From(ref)).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(ref.Name(), reflect.String, NewSpaceModuleKey(spaceID)), new(dbo4cockpit.ShareDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var shares []*dbo4cockpit.ShareDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return shares, nil
			}
			return nil, err
		}
		shares = append(shares, rec.Data().(*dbo4cockpit.ShareDbo))
	}
}

// GetCredential reads cockpit_credentials/{digest}.
func GetCredential(ctx context.Context, getter dal.Getter, digest string) (*dbo4cockpit.CredentialDbo, bool, error) {
	return getOptional[dbo4cockpit.CredentialDbo](ctx, getter, NewCredentialKey(digest))
}

// SetCredential writes cockpit_credentials/{digest}.
func SetCredential(ctx context.Context, setter dal.Setter, data *dbo4cockpit.CredentialDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewCredentialKey(data.Digest), data))
}

// DeleteCredential deletes cockpit_credentials/{digest}.
func DeleteCredential(ctx context.Context, deleter dal.Deleter, digest string) error {
	return deleter.Delete(ctx, NewCredentialKey(digest))
}

// ListCredentialsByOwner returns all credentials belonging to ownerUserID.
func ListCredentialsByOwner(ctx context.Context, qe dal.QueryExecutor, ownerUserID string) ([]*dbo4cockpit.CredentialDbo, error) {
	query := dal.NewQueryBuilder(dal.From(CredentialsCollectionRef())).
		WhereField("owner_user_id", dal.Equal, ownerUserID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(CredentialsCollectionRef().Name(), reflect.String, NewGlobalExtensionKey()), new(dbo4cockpit.CredentialDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var creds []*dbo4cockpit.CredentialDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return creds, nil
			}
			return nil, err
		}
		creds = append(creds, rec.Data().(*dbo4cockpit.CredentialDbo))
	}
}

// GetLatestSnapshot reads spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}/snapshots/latest.
func GetLatestSnapshot(ctx context.Context, getter dal.Getter, personalSpaceID, machineKeyID string) (*dbo4cockpit.SnapshotDbo, bool, error) {
	return getOptional[dbo4cockpit.SnapshotDbo](ctx, getter, NewLatestSnapshotKey(personalSpaceID, machineKeyID))
}

// SetLatestSnapshot writes spaces/{personalSpaceID}/ext/cockpit/machines/{machineKeyID}/snapshots/latest.
func SetLatestSnapshot(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID string, data *dbo4cockpit.SnapshotDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewLatestSnapshotKey(personalSpaceID, machineKeyID), data))
}

// DeleteLatestSnapshot deletes the latest snapshot document for a machine.
func DeleteLatestSnapshot(ctx context.Context, deleter dal.Deleter, personalSpaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewLatestSnapshotKey(personalSpaceID, machineKeyID))
}

// SetSnapshotHistory writes a history entry under a machine.
func SetSnapshotHistory(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID, historyID string, data *dbo4cockpit.SnapshotDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewSnapshotHistoryKey(personalSpaceID, machineKeyID, historyID), data))
}

// ListSnapshotHistoryKeys returns all history keys under a machine.
func ListSnapshotHistoryKeys(ctx context.Context, qe dal.QueryExecutor, personalSpaceID, machineKeyID string) ([]*record.Key, error) {
	query := dal.NewQueryBuilder(dal.From(SnapshotHistoryCollectionRef(personalSpaceID, machineKeyID))).
		SelectKeysOnly(reflect.String)
	return readAllKeys(ctx, qe, query)
}

// ListSnapshotHistoryKeysBefore returns history keys under a machine with accepted_at < cutoff.
func ListSnapshotHistoryKeysBefore(ctx context.Context, qe dal.QueryExecutor, personalSpaceID, machineKeyID string, cutoff time.Time) ([]*record.Key, error) {
	query := dal.NewQueryBuilder(dal.From(SnapshotHistoryCollectionRef(personalSpaceID, machineKeyID))).
		WhereField("accepted_at", dal.LessThen, cutoff.UTC()).
		SelectKeysOnly(reflect.String)
	return readAllKeys(ctx, qe, query)
}

// SetAuditEvent appends an immutable audit event under spaces/{spaceID}/ext/cockpit/audit/{id}.
func SetAuditEvent(ctx context.Context, setter dal.Setter, event *dbo4cockpit.AuditEventDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewAuditEventKey(event.SpaceID, event.ID), event))
}

// ListAuditEvents returns all audit events for spaceID.
func ListAuditEvents(ctx context.Context, qe dal.QueryExecutor, spaceID string) ([]*dbo4cockpit.AuditEventDbo, error) {
	ref := AuditCollectionRef(spaceID)
	query := dal.NewQueryBuilder(dal.From(ref)).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(ref.Name(), reflect.String, NewSpaceModuleKey(spaceID)), new(dbo4cockpit.AuditEventDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var events []*dbo4cockpit.AuditEventDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return events, nil
			}
			return nil, err
		}
		events = append(events, rec.Data().(*dbo4cockpit.AuditEventDbo))
	}
}

func readAllKeys(ctx context.Context, qe dal.QueryExecutor, query dal.StructuredQuery) ([]*record.Key, error) {
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var keys []*record.Key
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return keys, nil
			}
			return nil, err
		}
		keys = append(keys, rec.Key())
	}
}
