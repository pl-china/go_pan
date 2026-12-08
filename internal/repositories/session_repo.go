package repositories

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

type SessionRepository interface {
	Create(ctx context.Context, session *UserSession) error
	Delete(ctx context.Context, sid, uid string) error
	FindActive(ctx context.Context, sid, uid string, now int64) (*UserSession, error)
	RotateRefreshToken(ctx context.Context, sid, uid, oldTokenID, newTokenID string, now int64) (bool, error)
	TouchActiveSession(ctx context.Context, sid, uid string) (bool, error)
}

var ErrSessionNotFound = errors.New("active session not found")

type UserSession struct {
	SID        string `gorm:"column:sid;primaryKey"`
	UID        string `gorm:"column:uid"`
	ClientType string `gorm:"column:client_type"`
	ClientInfo string `gorm:"column:client_info"`

	RefreshTokenID string  `gorm:"column:refresh_token_id"`
	CreatedAtMS    int64   `gorm:"column:created_at"`
	LastUsedAtMS   int64   `gorm:"column:last_used_at"`
	ExpiresAtMS    int64   `gorm:"column:expires_at"`
	RevokedAtMS    *int64  `gorm:"column:revoked_at"`
	RevokeReason   *string `gorm:"column:revoke_reason"`
}

func (UserSession) TableName() string {
	return "user.user_sessions"
}

type sessionRepo struct {
	db *gorm.DB
}

func NewSessionRepo(db *gorm.DB) SessionRepository {
	return &sessionRepo{db: db}
}

func (r *sessionRepo) Create(ctx context.Context, session *UserSession) error {
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	return gorm.G[UserSession](r.db).Create(ctx, session)
}

func (r *sessionRepo) Delete(ctx context.Context, sid, uid string) error {
	if ctx == nil {
		return errors.New("context must not be nil")
	}
	_, err := gorm.G[UserSession](r.db).Where("sid = ? AND uid = ?", sid, uid).Delete(ctx)
	if err != nil {
		return err
	}

	return nil
}

func (r *sessionRepo) FindActive(ctx context.Context, sid, uid string, now int64) (*UserSession, error) {
	if ctx == nil {
		return nil, errors.New("context must not be nil")
	}
	session, err := gorm.G[UserSession](r.db).
		Where("sid = ? AND uid = ? AND revoked_at IS NULL AND expires_at > ?", sid, uid, now).
		First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}
	return &session, nil
}

func (r *sessionRepo) RotateRefreshToken(ctx context.Context, sid, uid, oldTokenID, newTokenID string, now int64) (bool, error) {
	if ctx == nil {
		return false, errors.New("context must not be nil")
	}
	rowsAffected, err := gorm.G[UserSession](r.db).
		Where("sid = ? AND uid = ? AND refresh_token_id = ? AND revoked_at IS NULL AND expires_at > ?", sid, uid, oldTokenID, now).
		Updates(ctx, UserSession{
			RefreshTokenID: newTokenID,
			LastUsedAtMS:   now,
		})
	if err != nil {
		return false, err
	}
	return rowsAffected == 1, nil
}

func (r *sessionRepo) TouchActiveSession(ctx context.Context, sid, uid string) (bool, error) {
	if ctx == nil {
		return false, errors.New("context must not be nil")
	}
	now := time.Now().UnixMilli()
	rowsAffected, err := gorm.G[UserSession](r.db).
		Where("sid = ? AND uid = ? AND revoked_at IS NULL AND expires_at > ?", sid, uid, now).
		Update(ctx, "last_used_at", now)
	if err != nil {
		return false, err
	}
	return rowsAffected == 1, nil
}
