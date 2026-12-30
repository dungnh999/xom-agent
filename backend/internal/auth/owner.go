package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	setupLifetime   = 30 * time.Minute
	sessionLifetime = 12 * time.Hour
	loginCooldown   = 30 * time.Second
)

var (
	errConfigured   = errors.New("owner already configured")
	errUnconfigured = errors.New("owner setup required")
	errSetupCode    = errors.New("invalid or expired setup code")
	errCredentials  = errors.New("invalid credentials")
	errThrottled    = errors.New("login throttled")
	errInvalid      = errors.New("invalid input")
)

type Owner struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Workspace string `json:"workspace"`
}

type State struct {
	SetupRequired bool   `json:"setupRequired"`
	Owner         *Owner `json:"owner,omitempty"`
	ExpiresAt     int64  `json:"expiresAt,omitempty"`
}

type AuditEvent struct {
	ID         int64  `json:"id"`
	Action     string `json:"action"`
	OccurredAt int64  `json:"occurredAt"`
}

type Service struct {
	db   *sql.DB
	now  func() time.Time
	slot chan struct{}
}

type setupInput struct {
	Owner
	Password  string `json:"password"`
	SetupCode string `json:"setupCode"`
}

type loginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type session struct {
	token string
	state State
}

func New(db *sql.DB) *Service {
	return &Service{db: db, now: time.Now, slot: make(chan struct{}, 1)}
}

func (s *Service) IssueSetupCode(ctx context.Context) (string, error) {
	code := newToken()
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO owner_bootstrap (id, token_hash, expires_at)
		SELECT 1, ?, ? WHERE NOT EXISTS (SELECT 1 FROM owner)
		ON CONFLICT (id) DO UPDATE SET token_hash = excluded.token_hash, expires_at = excluded.expires_at
	`, digest(code), s.now().Add(setupLifetime).Unix())
	if err != nil {
		return "", err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		err = errConfigured
	}
	if err != nil {
		return "", err
	}
	return code, nil
}

func (s *Service) state(ctx context.Context, token string) (State, error) {
	var o Owner
	var expiry sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT o.name, o.email, o.workspace, s.expires_at
		FROM owner o LEFT JOIN owner_session s
		ON s.owner_id = o.id AND s.token_hash = ? AND s.expires_at > ?
		WHERE o.id = 1
	`, digest(token), s.now().Unix()).Scan(&o.Name, &o.Email, &o.Workspace, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return State{SetupRequired: true}, nil
	}
	if err != nil || !expiry.Valid {
		return State{}, err
	}
	return State{Owner: &o, ExpiresAt: expiry.Int64}, nil
}

func (s *Service) setup(ctx context.Context, input setupInput) (session, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Workspace = strings.TrimSpace(input.Workspace)
	input.Email = normalizeEmail(input.Email)
	addr, err := mail.ParseAddress(input.Email)
	if err != nil || addr.Address != input.Email || len(input.Email) > 254 ||
		!validLabel(input.Name) || !validLabel(input.Workspace) ||
		utf8.RuneCountInString(input.Password) < 15 || len(input.Password) > 1024 {
		return session{}, errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return session{}, err
	}
	defer tx.Rollback()

	var configured bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM owner)").Scan(&configured); err != nil {
		return session{}, err
	}
	if configured {
		return session{}, errConfigured
	}
	now := s.now()
	var stored []byte
	err = tx.QueryRowContext(ctx, "SELECT token_hash FROM owner_bootstrap WHERE id = 1 AND expires_at > ?", now.Unix()).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) || err == nil && subtle.ConstantTimeCompare(stored, digest(input.SetupCode)) != 1 {
		return session{}, errSetupCode
	}
	if err != nil {
		return session{}, err
	}
	hash := hashPassword(input.Password)
	if _, err := tx.ExecContext(ctx, "INSERT INTO owner VALUES (1, ?, ?, ?, ?)", input.Name, input.Email, input.Workspace, hash); err != nil {
		return session{}, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM owner_bootstrap WHERE id = 1"); err != nil {
		return session{}, err
	}
	return finishSession(ctx, tx, input.Owner, "owner.setup", now)
}

func (s *Service) login(ctx context.Context, input loginInput) (session, error) {
	if input.Email == "" || len(input.Email) > 254 || input.Password == "" || len(input.Password) > 1024 {
		return session{}, errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return session{}, err
	}
	defer tx.Rollback()
	var o Owner
	var hash []byte
	err = tx.QueryRowContext(ctx, "SELECT name, email, workspace, password_hash FROM owner WHERE id = 1").Scan(&o.Name, &o.Email, &o.Workspace, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return session{}, errUnconfigured
	}
	if err != nil {
		return session{}, err
	}

	now := s.now()
	var failures int
	var last, retry int64
	if err := tx.QueryRowContext(ctx, "SELECT failures, last_failure, retry_at FROM owner_login_limit WHERE id = 1").Scan(&failures, &last, &retry); err != nil {
		return session{}, err
	}
	if now.Unix() < retry {
		return session{}, errThrottled
	}
	if !verifyPassword(input.Password, hash) || normalizeEmail(input.Email) != o.Email {
		if now.Unix()-last >= 600 {
			failures = 0
		}
		failures++
		retry = 0
		if failures >= 5 {
			retry = now.Add(loginCooldown).Unix()
		}
		if _, err := tx.ExecContext(ctx, "UPDATE owner_login_limit SET failures = ?, last_failure = ?, retry_at = ? WHERE id = 1", failures, now.Unix(), retry); err != nil {
			return session{}, err
		}
		if err := audit(ctx, tx, "owner.login_failed", now); err != nil {
			return session{}, err
		}
		if err := tx.Commit(); err != nil {
			return session{}, err
		}
		return session{}, errCredentials
	}
	if _, err := tx.ExecContext(ctx, "UPDATE owner_login_limit SET failures = 0, last_failure = 0, retry_at = 0 WHERE id = 1"); err != nil {
		return session{}, err
	}
	return finishSession(ctx, tx, o, "owner.login", now)
}

func finishSession(ctx context.Context, tx *sql.Tx, owner Owner, action string, now time.Time) (session, error) {
	token := newToken()
	expiry := now.Add(sessionLifetime).Unix()
	if _, err := tx.ExecContext(ctx, "DELETE FROM owner_session WHERE expires_at <= ?", now.Unix()); err != nil {
		return session{}, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO owner_session VALUES (?, 1, ?)", digest(token), expiry); err != nil {
		return session{}, err
	}
	if err := audit(ctx, tx, action, now); err != nil {
		return session{}, err
	}
	if err := tx.Commit(); err != nil {
		return session{}, err
	}
	return session{token: token, state: State{Owner: &owner, ExpiresAt: expiry}}, nil
}

func (s *Service) logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "DELETE FROM owner_session WHERE token_hash = ?", digest(token))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		if err := audit(ctx, tx, "owner.logout", s.now()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func audit(ctx context.Context, tx *sql.Tx, action string, now time.Time) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO auth_audit (action, occurred_at) VALUES (?, ?)", action, now.Unix())
	return err
}

func (s *Service) events(ctx context.Context) ([]AuditEvent, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, action, occurred_at FROM auth_audit ORDER BY id DESC LIMIT 50")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]AuditEvent, 0)
	for rows.Next() {
		var event AuditEvent
		if err := rows.Scan(&event.ID, &event.Action, &event.OccurredAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func validLabel(label string) bool {
	return label != "" && utf8.RuneCountInString(label) <= 80 && strings.IndexFunc(label, unicode.IsControl) == -1
}

func newToken() string { return base64.RawURLEncoding.EncodeToString(randomBytes(32)) }

func randomBytes(size int) []byte {
	bytes := make([]byte, size)
	rand.Read(bytes)
	return bytes
}

func digest(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func hashPassword(password string) []byte {
	salt := randomBytes(16)
	// Version 1: Argon2id, 19 MiB, two passes, one lane, 32-byte key.
	return append(append([]byte{1}, salt...), argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)...)
}

func verifyPassword(password string, stored []byte) bool {
	return len(stored) == 49 && stored[0] == 1 &&
		subtle.ConstantTimeCompare(stored[17:], argon2.IDKey([]byte(password), stored[1:17], 2, 19*1024, 1, 32)) == 1
}
