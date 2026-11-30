package dal4console

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/console/backend/dbo4console"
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

// GetSpaceModule reads spaces/{spaceID}/ext/console.
func GetSpaceModule(ctx context.Context, getter dal.Getter, spaceID string) (*dbo4console.SpaceModuleDbo, bool, error) {
	return getOptional[dbo4console.SpaceModuleDbo](ctx, getter, NewSpaceModuleKey(spaceID))
}

// SetSpaceModule writes spaces/{spaceID}/ext/console.
func SetSpaceModule(ctx context.Context, setter dal.Setter, spaceID string, data *dbo4console.SpaceModuleDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewSpaceModuleKey(spaceID), data))
}

// GetGrant reads console_grants/{deviceCodeDigest}.
func GetGrant(ctx context.Context, getter dal.Getter, deviceCodeDigest string) (*dbo4console.GrantDbo, bool, error) {
	return getOptional[dbo4console.GrantDbo](ctx, getter, NewGrantKey(deviceCodeDigest))
}

// SetGrant writes console_grants/{deviceCodeDigest}.
func SetGrant(ctx context.Context, setter dal.Setter, data *dbo4console.GrantDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewGrantKey(data.DeviceCodeDigest), data))
}

// DeleteGrant deletes console_grants/{deviceCodeDigest}.
func DeleteGrant(ctx context.Context, deleter dal.Deleter, deviceCodeDigest string) error {
	return deleter.Delete(ctx, NewGrantKey(deviceCodeDigest))
}

// FindGrantByUserCodeDigest queries ext/console/console_grants by user_code_digest.
func FindGrantByUserCodeDigest(ctx context.Context, qe dal.QueryExecutor, userCodeDigest string) (*dbo4console.GrantDbo, bool, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("user_code_digest", dal.Equal, userCodeDigest).
		Limit(1).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(GrantsCollectionRef().Name(), reflect.String, NewGlobalExtensionKey()), new(dbo4console.GrantDbo))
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
	return rec.Data().(*dbo4console.GrantDbo), true, nil
}

// ListGrantsDeleteBefore returns keys of grants whose delete_after <= cutoff.
func ListGrantsDeleteBefore(ctx context.Context, qe dal.QueryExecutor, cutoff time.Time) ([]*record.Key, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("delete_after", dal.LessOrEqual, cutoff.UTC()).
		SelectKeysOnly(reflect.String)
	return readAllKeys(ctx, qe, query)
}

// GetMachine reads spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}.
func GetMachine(ctx context.Context, getter dal.Getter, personalSpaceID, machineKeyID string) (*dbo4console.MachineDbo, bool, error) {
	return getOptional[dbo4console.MachineDbo](ctx, getter, NewMachineKey(personalSpaceID, machineKeyID))
}

// SetMachine writes spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}.
func SetMachine(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID string, data *dbo4console.MachineDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewMachineKey(personalSpaceID, machineKeyID), data))
}

// DeleteMachine deletes spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}.
func DeleteMachine(ctx context.Context, deleter dal.Deleter, personalSpaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewMachineKey(personalSpaceID, machineKeyID))
}

// ListMachines returns all machine records under spaces/{personalSpaceID}/ext/console/machines.
func ListMachines(ctx context.Context, qe dal.QueryExecutor, personalSpaceID string) ([]*dbo4console.MachineDbo, error) {
	ref := MachinesCollectionRef(personalSpaceID)
	query := dal.NewQueryBuilder(dal.From(ref)).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(ref.Name(), reflect.String, NewSpaceModuleKey(personalSpaceID)), new(dbo4console.MachineDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var machines []*dbo4console.MachineDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return machines, nil
			}
			return nil, err
		}
		machines = append(machines, rec.Data().(*dbo4console.MachineDbo))
	}
}

// GetShare reads spaces/{spaceID}/ext/console/shares/{machineKeyID}.
func GetShare(ctx context.Context, getter dal.Getter, spaceID, machineKeyID string) (*dbo4console.ShareDbo, bool, error) {
	return getOptional[dbo4console.ShareDbo](ctx, getter, NewShareKey(spaceID, machineKeyID))
}

// SetShare writes spaces/{spaceID}/ext/console/shares/{machineKeyID}.
func SetShare(ctx context.Context, setter dal.Setter, data *dbo4console.ShareDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewShareKey(data.SpaceID, data.MachineKeyID), data))
}

// DeleteShare deletes spaces/{spaceID}/ext/console/shares/{machineKeyID}.
func DeleteShare(ctx context.Context, deleter dal.Deleter, spaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewShareKey(spaceID, machineKeyID))
}

// ListShares returns all share records under spaces/{spaceID}/ext/console/shares.
func ListShares(ctx context.Context, qe dal.QueryExecutor, spaceID string) ([]*dbo4console.ShareDbo, error) {
	ref := SharesCollectionRef(spaceID)
	query := dal.NewQueryBuilder(dal.From(ref)).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(ref.Name(), reflect.String, NewSpaceModuleKey(spaceID)), new(dbo4console.ShareDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var shares []*dbo4console.ShareDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return shares, nil
			}
			return nil, err
		}
		shares = append(shares, rec.Data().(*dbo4console.ShareDbo))
	}
}

// GetCredential reads console_credentials/{digest}.
func GetCredential(ctx context.Context, getter dal.Getter, digest string) (*dbo4console.CredentialDbo, bool, error) {
	return getOptional[dbo4console.CredentialDbo](ctx, getter, NewCredentialKey(digest))
}

// SetCredential writes console_credentials/{digest}.
func SetCredential(ctx context.Context, setter dal.Setter, data *dbo4console.CredentialDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewCredentialKey(data.Digest), data))
}

// DeleteCredential deletes console_credentials/{digest}.
func DeleteCredential(ctx context.Context, deleter dal.Deleter, digest string) error {
	return deleter.Delete(ctx, NewCredentialKey(digest))
}

// ListCredentialsByOwner returns all credentials belonging to ownerUserID.
func ListCredentialsByOwner(ctx context.Context, qe dal.QueryExecutor, ownerUserID string) ([]*dbo4console.CredentialDbo, error) {
	query := dal.NewQueryBuilder(dal.From(CredentialsCollectionRef())).
		WhereField("owner_user_id", dal.Equal, ownerUserID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(CredentialsCollectionRef().Name(), reflect.String, NewGlobalExtensionKey()), new(dbo4console.CredentialDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var creds []*dbo4console.CredentialDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return creds, nil
			}
			return nil, err
		}
		creds = append(creds, rec.Data().(*dbo4console.CredentialDbo))
	}
}

// GetLatestSnapshot reads spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}/snapshots/latest.
func GetLatestSnapshot(ctx context.Context, getter dal.Getter, personalSpaceID, machineKeyID string) (*dbo4console.SnapshotDbo, bool, error) {
	return getOptional[dbo4console.SnapshotDbo](ctx, getter, NewLatestSnapshotKey(personalSpaceID, machineKeyID))
}

// SetLatestSnapshot writes spaces/{personalSpaceID}/ext/console/machines/{machineKeyID}/snapshots/latest.
func SetLatestSnapshot(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID string, data *dbo4console.SnapshotDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewLatestSnapshotKey(personalSpaceID, machineKeyID), data))
}

// DeleteLatestSnapshot deletes the latest snapshot document for a machine.
func DeleteLatestSnapshot(ctx context.Context, deleter dal.Deleter, personalSpaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewLatestSnapshotKey(personalSpaceID, machineKeyID))
}

// SetSnapshotHistory writes a history entry under a machine.
func SetSnapshotHistory(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID, historyID string, data *dbo4console.SnapshotDbo) error {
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

// SetAuditEvent appends an immutable audit event under spaces/{spaceID}/ext/console/audit/{id}.
func SetAuditEvent(ctx context.Context, setter dal.Setter, event *dbo4console.AuditEventDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewAuditEventKey(event.SpaceID, event.ID), event))
}

// ListAuditEvents returns all audit events for spaceID.
func ListAuditEvents(ctx context.Context, qe dal.QueryExecutor, spaceID string) ([]*dbo4console.AuditEventDbo, error) {
	ref := AuditCollectionRef(spaceID)
	query := dal.NewQueryBuilder(dal.From(ref)).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(ref.Name(), reflect.String, NewSpaceModuleKey(spaceID)), new(dbo4console.AuditEventDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var events []*dbo4console.AuditEventDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return events, nil
			}
			return nil, err
		}
		events = append(events, rec.Data().(*dbo4console.AuditEventDbo))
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
