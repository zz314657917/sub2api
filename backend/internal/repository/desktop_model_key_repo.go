package repository

import (
	"context"
	"database/sql"

	"entgo.io/ent/dialect"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// EnsureDesktopModelKey keeps a permanent binding even when the key is deleted.
// Locking the owner row serializes first claims across all server instances.
func (r *apiKeyRepository) EnsureDesktopModelKey(ctx context.Context, userID int64, clientID string, build func(context.Context) (*service.APIKey, *service.APIKey, error)) (*service.APIKey, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	ctx = dbent.NewTxContext(ctx, tx)
	ownerQuery := tx.User.Query().Where(user.IDEQ(userID), user.DeletedAtIsNil())
	if r.client.Driver().Dialect() != dialect.SQLite {
		ownerQuery = ownerQuery.ForUpdate()
	}
	owner, err := ownerQuery.Only(ctx)
	if dbent.IsNotFound(err) {
		return nil, service.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	if owner.Status != service.StatusActive {
		return nil, service.ErrUserNotActive
	}

	rows, err := tx.Client().QueryContext(ctx, `SELECT api_key_id FROM desktop_model_key_bindings WHERE user_id = $1 AND client_id = $2`, userID, clientID)
	if err != nil {
		return nil, err
	}
	var keyID sql.NullInt64
	bound := rows.Next()
	if bound {
		err = rows.Scan(&keyID)
	}
	if err == nil {
		err = rows.Err()
	}
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if bound {
		if !keyID.Valid {
			return nil, service.ErrDesktopModelKeyUnavailable
		}
		entity, err := tx.APIKey.Query().Where(apikey.IDEQ(keyID.Int64), apikey.UserIDEQ(userID), apikey.DeletedAtIsNil()).Only(ctx)
		if dbent.IsNotFound(err) {
			return nil, service.ErrDesktopModelKeyUnavailable
		}
		if err != nil {
			return nil, err
		}
		key := apiKeyEntityToService(entity)
		if !key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() {
			return nil, service.ErrDesktopModelKeyUnavailable
		}
		if err := r.loadAPIKeyMultiGroupRoutes(ctx, key); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return key, nil
	}

	ordinary, desktop, err := build(ctx)
	if err != nil {
		return nil, err
	}
	if ordinary == nil || desktop == nil || ordinary.UserID != userID || desktop.UserID != userID {
		return nil, service.ErrServiceUnavailable
	}
	// Disabled, exhausted and expired keys still count as ordinary existing keys.
	exists, err := tx.APIKey.Query().Where(apikey.UserIDEQ(userID), apikey.DeletedAtIsNil()).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if !exists {
		if err := r.Create(ctx, ordinary); err != nil {
			return nil, err
		}
	}
	if err := r.Create(ctx, desktop); err != nil {
		return nil, err
	}
	if _, err := tx.Client().ExecContext(ctx, `INSERT INTO desktop_model_key_bindings (user_id, client_id, api_key_id) VALUES ($1, $2, $3)`, userID, clientID, desktop.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return desktop, nil
}

var _ service.DesktopModelKeyRepository = (*apiKeyRepository)(nil)
