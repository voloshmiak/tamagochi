package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voloshmiak/tamagochi/internal/platform/pg"
	"github.com/voloshmiak/tamagochi/internal/platform/pg/pgdb"
)

type PgUserRepository struct {
	Pool *pgxpool.Pool
}

func (r PgUserRepository) Create(ctx context.Context, u User) error {
	err := pg.Queries(ctx, r.Pool).CreateUser(ctx, pgdb.CreateUserParams{
		ID:            u.ID,
		Email:         u.Email,
		Nickname:      u.Nickname,
		PasswordHash:  u.PasswordHash,
		EmailVerified: u.EmailVerified,
		CreatedAt:     u.CreatedAt,
	})
	switch pg.UniqueViolation(err) {
	case "":
	case "users_email_key":
		return ErrEmailTaken
	case "users_nickname_key":
		return ErrNicknameTaken
	}
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (r PgUserRepository) ByID(ctx context.Context, id string) (User, error) {
	return userOf(pg.Queries(ctx, r.Pool).UserByID(ctx, id))
}

func (r PgUserRepository) ByIDs(ctx context.Context, ids []string) ([]User, error) {
	rows, err := pg.Queries(ctx, r.Pool).UsersByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("users by ids: %w", err)
	}
	out := make([]User, 0, len(rows))
	for _, row := range rows {
		u, err := userOf(row, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func (r PgUserRepository) ByEmail(ctx context.Context, email string) (User, error) {
	return userOf(pg.Queries(ctx, r.Pool).UserByEmail(ctx, email))
}

func (r PgUserRepository) ByNickname(ctx context.Context, nickname string) (User, error) {
	u, err := userOf(pg.Queries(ctx, r.Pool).UserByNickname(ctx, nickname))
	if err != nil {
		return User{}, fmt.Errorf("%w (nickname %q)", err, nickname)
	}
	return u, nil
}

func (r PgUserRepository) SearchByNickname(ctx context.Context, prefix string, limit int) ([]User, error) {
	rows, err := pg.Queries(ctx, r.Pool).SearchUsersByNickname(ctx, pgdb.SearchUsersByNicknameParams{
		Prefix:     escapeLike(prefix),
		MaxResults: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("search users: %w", err)
	}
	out := make([]User, 0, len(rows))
	for _, row := range rows {
		u, err := userOf(row, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

// escapeLike екранує % і _ у тексті від користувача, щоб LIKE шукав їх як звичайні символи
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r PgUserRepository) MarkEmailVerified(ctx context.Context, id string) error {
	n, err := pg.Queries(ctx, r.Pool).MarkEmailVerified(ctx, id)
	if err != nil {
		return fmt.Errorf("mark email verified: %w", err)
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r PgUserRepository) UpdateProfile(ctx context.Context, id, nickname, avatar string) error {
	n, err := pg.Queries(ctx, r.Pool).UpdateUserProfile(ctx, pgdb.UpdateUserProfileParams{ID: id, Nickname: nickname, Avatar: avatar})
	// два гравці одночасно взяли один нікнейм: другий упирається в унікальний індекс
	if pg.UniqueViolation(err) == "users_nickname_key" {
		return ErrNicknameTaken
	}
	if err != nil {
		return fmt.Errorf("update profile: %w", err)
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r PgUserRepository) Delete(ctx context.Context, id string) error {
	n, err := pg.Queries(ctx, r.Pool).DeleteUser(ctx, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r PgUserRepository) SetPassword(ctx context.Context, id string, hash []byte) error {
	n, err := pg.Queries(ctx, r.Pool).SetPassword(ctx, pgdb.SetPasswordParams{ID: id, PasswordHash: hash})
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func userOf(row pgdb.User, err error) (User, error) {
	if pg.IsNoRows(err) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("load user: %w", err)
	}
	return User{
		ID:            row.ID,
		Email:         row.Email,
		Nickname:      row.Nickname,
		PasswordHash:  row.PasswordHash,
		EmailVerified: row.EmailVerified,
		CreatedAt:     row.CreatedAt,
		Avatar:        row.Avatar,
	}, nil
}

type PgVerificationRepository struct {
	Pool *pgxpool.Pool
}

func (r PgVerificationRepository) Save(ctx context.Context, v Verification) error {
	err := pg.Queries(ctx, r.Pool).CreateEmailVerification(ctx, pgdb.CreateEmailVerificationParams{
		TokenHash: v.TokenHash,
		UserID:    v.UserID,
		ExpiresAt: v.ExpiresAt,
	})
	if err != nil {
		return fmt.Errorf("save verification: %w", err)
	}
	return nil
}

func (r PgVerificationRepository) Consume(ctx context.Context, tokenHash string) (Verification, error) {
	row, err := pg.Queries(ctx, r.Pool).ConsumeEmailVerification(ctx, tokenHash)
	if pg.IsNoRows(err) {
		return Verification{}, ErrVerificationInvalid
	}
	if err != nil {
		return Verification{}, fmt.Errorf("consume verification: %w", err)
	}
	return Verification{TokenHash: row.TokenHash, UserID: row.UserID, ExpiresAt: row.ExpiresAt}, nil
}

type PgIdentityRepository struct {
	Pool *pgxpool.Pool
}

func (r PgIdentityRepository) UserID(ctx context.Context, provider, subject string) (string, error) {
	userID, err := pg.Queries(ctx, r.Pool).UserIDByIdentity(ctx, pgdb.UserIDByIdentityParams{Provider: provider, Subject: subject})
	if pg.IsNoRows(err) {
		return "", ErrIdentityNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load identity: %w", err)
	}
	return userID, nil
}

func (r PgIdentityRepository) Link(ctx context.Context, provider, subject, userID string, at time.Time) error {
	err := pg.Queries(ctx, r.Pool).LinkIdentity(ctx, pgdb.LinkIdentityParams{Provider: provider, Subject: subject, UserID: userID, CreatedAt: at})
	if err != nil {
		return fmt.Errorf("link identity: %w", err)
	}
	return nil
}

type PgPasswordResetRepository struct {
	Pool *pgxpool.Pool
}

func (r PgPasswordResetRepository) Save(ctx context.Context, t ResetToken) error {
	err := pg.Queries(ctx, r.Pool).CreatePasswordReset(ctx, pgdb.CreatePasswordResetParams{
		TokenHash: t.TokenHash,
		UserID:    t.UserID,
		ExpiresAt: t.ExpiresAt,
	})
	if err != nil {
		return fmt.Errorf("save password reset: %w", err)
	}
	return nil
}

func (r PgPasswordResetRepository) Consume(ctx context.Context, tokenHash string) (ResetToken, error) {
	row, err := pg.Queries(ctx, r.Pool).ConsumePasswordReset(ctx, tokenHash)
	if pg.IsNoRows(err) {
		return ResetToken{}, ErrResetInvalid
	}
	if err != nil {
		return ResetToken{}, fmt.Errorf("consume password reset: %w", err)
	}
	return ResetToken{TokenHash: row.TokenHash, UserID: row.UserID, ExpiresAt: row.ExpiresAt}, nil
}

func (r PgPasswordResetRepository) ExistsExpiringAfter(ctx context.Context, userID string, after time.Time) (bool, error) {
	ok, err := pg.Queries(ctx, r.Pool).PasswordResetExpiringAfter(ctx, pgdb.PasswordResetExpiringAfterParams{UserID: userID, After: after})
	if err != nil {
		return false, fmt.Errorf("check password reset: %w", err)
	}
	return ok, nil
}

func (r PgPasswordResetRepository) DeleteForUser(ctx context.Context, userID string) error {
	if err := pg.Queries(ctx, r.Pool).DeletePasswordResets(ctx, userID); err != nil {
		return fmt.Errorf("delete password resets: %w", err)
	}
	return nil
}
