package auth

import (
	"context"
	"crm.local/internal/db"
	"crm.local/internal/permissions"
	"database/sql"
	"errors"
	"time"
)

var ErrCurrentPassword = errors.New("current password is incorrect")
var ErrPasswordLength = errors.New("password must contain between 8 and 4096 bytes")
var ErrPasswordChanged = errors.New("password changed concurrently; try again")

// ChangePassword verifies the existing password and revokes every other session
// in the same transaction. A concurrent password change cannot overwrite it.
func ChangePassword(ctx context.Context, database *db.DB, actor permissions.AuthContext, current, next, keepToken string) error {
	if actor.ActorType != "user" {
		return permissions.ErrScopeDenied
	}
	if err := permissions.Authorize(actor, "settings:write"); err != nil {
		return err
	}
	if len(next) < 8 || len(next) > 4096 || len(current) > 4096 {
		return ErrPasswordLength
	}
	var oldHash string
	if err := database.SQL().QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=? AND workspace_id=?", actor.ActorID, actor.WorkspaceID).Scan(&oldHash); err != nil {
		return ErrCurrentPassword
	}
	valid, err := VerifyArgon2Context(ctx, oldHash, current)
	if err != nil {
		return err
	}
	if !valid {
		return ErrCurrentPassword
	}
	newHash, err := HashArgon2Context(ctx, next)
	if err != nil {
		return err
	}
	return database.Transaction(ctx, func(tx *sql.Tx) error {
		now := time.Now().UTC().Format(time.RFC3339Nano)
		result, err := tx.ExecContext(ctx, "UPDATE users SET password_hash=?, updated_at=? WHERE id=? AND workspace_id=? AND password_hash=?", newHash, now, actor.ActorID, actor.WorkspaceID, oldHash)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrPasswordChanged
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=? AND id<>?", actor.ActorID, sessionHash(keepToken)); err != nil {
			return err
		}
		// Revoke OAuth access/refresh tokens and invalidate pending authorization codes on password change.
		if _, err := tx.ExecContext(ctx, "UPDATE oauth_access_tokens SET revoked_at=? WHERE user_id=? AND workspace_id=? AND revoked_at IS NULL", now, actor.ActorID, actor.WorkspaceID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE oauth_authorization_codes SET used_at=? WHERE user_id=? AND workspace_id=? AND used_at IS NULL", now, actor.ActorID, actor.WorkspaceID)
		return err
	})
}
