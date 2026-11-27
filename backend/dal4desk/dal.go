package dal4desk

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-dev/desk/backend/dbo4desk"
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

// GetSpaceModule reads spaces/{spaceID}/ext/desk.
func GetSpaceModule(ctx context.Context, getter dal.Getter, spaceID string) (*dbo4desk.SpaceModuleDbo, bool, error) {
	return getOptional[dbo4desk.SpaceModuleDbo](ctx, getter, NewSpaceModuleKey(spaceID))
}

// SetSpaceModule writes spaces/{spaceID}/ext/desk.
func SetSpaceModule(ctx context.Context, setter dal.Setter, spaceID string, data *dbo4desk.SpaceModuleDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewSpaceModuleKey(spaceID), data))
}

// GetGrant reads desk_grants/{deviceCodeDigest}.
func GetGrant(ctx context.Context, getter dal.Getter, deviceCodeDigest string) (*dbo4desk.GrantDbo, bool, error) {
	return getOptional[dbo4desk.GrantDbo](ctx, getter, NewGrantKey(deviceCodeDigest))
}

// SetGrant writes desk_grants/{deviceCodeDigest}.
func SetGrant(ctx context.Context, setter dal.Setter, data *dbo4desk.GrantDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewGrantKey(data.DeviceCodeDigest), data))
}

// DeleteGrant deletes desk_grants/{deviceCodeDigest}.
func DeleteGrant(ctx context.Context, deleter dal.Deleter, deviceCodeDigest string) error {
	return deleter.Delete(ctx, NewGrantKey(deviceCodeDigest))
}

// FindGrantByUserCodeDigest queries desk_grants by user_code_digest.
func FindGrantByUserCodeDigest(ctx context.Context, qe dal.QueryExecutor, userCodeDigest string) (*dbo4desk.GrantDbo, bool, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("user_code_digest", dal.Equal, userCodeDigest).
		Limit(1).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(GrantsCollectionRef().Name(), reflect.String, new(dbo4desk.GrantDbo))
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
	return rec.Data().(*dbo4desk.GrantDbo), true, nil
}

// ListGrantsDeleteBefore returns keys of grants whose delete_after <= cutoff.
func ListGrantsDeleteBefore(ctx context.Context, qe dal.QueryExecutor, cutoff time.Time) ([]*record.Key, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("delete_after", dal.LessOrEqual, cutoff.UTC()).
		SelectKeysOnly(reflect.String)
	return readAllKeys(ctx, qe, query)
}

// ListGrantsRecordsDeleteBefore returns grant records whose delete_after <= cutoff.
func ListGrantsRecordsDeleteBefore(ctx context.Context, qe dal.QueryExecutor, cutoff time.Time) ([]*dbo4desk.GrantDbo, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("delete_after", dal.LessOrEqual, cutoff.UTC()).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(GrantsCollectionRef().Name(), reflect.String, new(dbo4desk.GrantDbo))
		})
	return readAllGrants(ctx, qe, query)
}

// ListExpiredApprovedGrants returns approved grants whose pickup_expires_at <= cutoff.
func ListExpiredApprovedGrants(ctx context.Context, qe dal.QueryExecutor, cutoff time.Time) ([]*dbo4desk.GrantDbo, error) {
	query := dal.NewQueryBuilder(dal.From(GrantsCollectionRef())).
		WhereField("state", dal.Equal, string(dbo4desk.GrantStateApproved)).
		WhereField("pickup_expires_at", dal.LessOrEqual, cutoff.UTC()).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(GrantsCollectionRef().Name(), reflect.String, new(dbo4desk.GrantDbo))
		})
	return readAllGrants(ctx, qe, query)
}

func readAllGrants(ctx context.Context, qe dal.QueryExecutor, query dal.StructuredQuery) ([]*dbo4desk.GrantDbo, error) {
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var grants []*dbo4desk.GrantDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return grants, nil
			}
			return nil, err
		}
		grants = append(grants, rec.Data().(*dbo4desk.GrantDbo))
	}
}

// GetMachine reads spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}.
func GetMachine(ctx context.Context, getter dal.Getter, personalSpaceID, machineKeyID string) (*dbo4desk.MachineDbo, bool, error) {
	return getOptional[dbo4desk.MachineDbo](ctx, getter, NewMachineKey(personalSpaceID, machineKeyID))
}

// SetMachine writes spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}.
func SetMachine(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID string, data *dbo4desk.MachineDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewMachineKey(personalSpaceID, machineKeyID), data))
}

// DeleteMachine deletes spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}.
func DeleteMachine(ctx context.Context, deleter dal.Deleter, personalSpaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewMachineKey(personalSpaceID, machineKeyID))
}

// GetShare reads spaces/{spaceID}/ext/desk/shares/{machineKeyID}.
func GetShare(ctx context.Context, getter dal.Getter, spaceID, machineKeyID string) (*dbo4desk.ShareDbo, bool, error) {
	return getOptional[dbo4desk.ShareDbo](ctx, getter, NewShareKey(spaceID, machineKeyID))
}

// SetShare writes spaces/{spaceID}/ext/desk/shares/{machineKeyID}.
func SetShare(ctx context.Context, setter dal.Setter, data *dbo4desk.ShareDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewShareKey(data.SpaceID, data.MachineKeyID), data))
}

// DeleteShare deletes spaces/{spaceID}/ext/desk/shares/{machineKeyID}.
func DeleteShare(ctx context.Context, deleter dal.Deleter, spaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewShareKey(spaceID, machineKeyID))
}

// GetCredential reads desk_credentials/{digest}.
func GetCredential(ctx context.Context, getter dal.Getter, digest string) (*dbo4desk.CredentialDbo, bool, error) {
	return getOptional[dbo4desk.CredentialDbo](ctx, getter, NewCredentialKey(digest))
}

// SetCredential writes desk_credentials/{digest}.
func SetCredential(ctx context.Context, setter dal.Setter, data *dbo4desk.CredentialDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewCredentialKey(data.Digest), data))
}

// DeleteCredential deletes desk_credentials/{digest}.
func DeleteCredential(ctx context.Context, deleter dal.Deleter, digest string) error {
	return deleter.Delete(ctx, NewCredentialKey(digest))
}

// ListCredentialsByOwner returns all credentials belonging to ownerUserID.
func ListCredentialsByOwner(ctx context.Context, qe dal.QueryExecutor, ownerUserID string) ([]*dbo4desk.CredentialDbo, error) {
	query := dal.NewQueryBuilder(dal.From(CredentialsCollectionRef())).
		WhereField("owner_user_id", dal.Equal, ownerUserID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(CredentialsCollectionRef().Name(), reflect.String, new(dbo4desk.CredentialDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var creds []*dbo4desk.CredentialDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return creds, nil
			}
			return nil, err
		}
		creds = append(creds, rec.Data().(*dbo4desk.CredentialDbo))
	}
}

// GetLatestSnapshot reads spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}/snapshots/latest.
func GetLatestSnapshot(ctx context.Context, getter dal.Getter, personalSpaceID, machineKeyID string) (*dbo4desk.SnapshotDbo, bool, error) {
	return getOptional[dbo4desk.SnapshotDbo](ctx, getter, NewLatestSnapshotKey(personalSpaceID, machineKeyID))
}

// SetLatestSnapshot writes spaces/{personalSpaceID}/ext/desk/machines/{machineKeyID}/snapshots/latest.
func SetLatestSnapshot(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID string, data *dbo4desk.SnapshotDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewLatestSnapshotKey(personalSpaceID, machineKeyID), data))
}

// DeleteLatestSnapshot deletes the latest snapshot document for a machine.
func DeleteLatestSnapshot(ctx context.Context, deleter dal.Deleter, personalSpaceID, machineKeyID string) error {
	return deleter.Delete(ctx, NewLatestSnapshotKey(personalSpaceID, machineKeyID))
}

// SetSnapshotHistory writes a history entry under a machine.
func SetSnapshotHistory(ctx context.Context, setter dal.Setter, personalSpaceID, machineKeyID, historyID string, data *dbo4desk.SnapshotDbo) error {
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

// SetAuditEvent appends an immutable audit event under spaces/{spaceID}/ext/desk/audit/{id}.
func SetAuditEvent(ctx context.Context, setter dal.Setter, event *dbo4desk.AuditEventDbo) error {
	return setter.Set(ctx, record.NewRecordWithData(NewAuditEventKey(event.SpaceID, event.ID), event))
}

// ListAuditEvents returns all audit events for spaceID.
func ListAuditEvents(ctx context.Context, qe dal.QueryExecutor, spaceID string) ([]*dbo4desk.AuditEventDbo, error) {
	ref := AuditCollectionRef(spaceID)
	query := dal.NewQueryBuilder(dal.From(ref)).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(ref.Name(), reflect.String, new(dbo4desk.AuditEventDbo))
		})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	var events []*dbo4desk.AuditEventDbo
	for {
		rec, err := reader.Next()
		if err != nil {
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return events, nil
			}
			return nil, err
		}
		events = append(events, rec.Data().(*dbo4desk.AuditEventDbo))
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
