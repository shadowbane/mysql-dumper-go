package logintoken

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const (
	// 32 unambiguous uppercase alphanumeric characters (excludes 0/O, 1/I/L).
	// 256 % 32 == 0 so byte & 0x1F is perfectly uniform with zero modulo bias.
	alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	CodeLen  = 8

	maxVerifyAttempts   = 5
	emailWindowLimit    = 5
	ipWindowLimit       = 15
	rateLimitWindow     = 15 * time.Minute
)

var (
	ErrInvalidOrExpired = errors.New("The sign-in code is invalid or has expired.")
	ErrTooManyAttempts  = errors.New("Too many incorrect attempts. Please request a new sign-in code.")
)

type RateLimitError struct {
	RetryAfterSeconds int
	Message           string
}

func (e *RateLimitError) Error() string { return e.Message }

type windowBucket struct {
	Count     int   `json:"count"`
	ResetUnix int64 `json:"reset_unix"`
}

// GenerateCode returns a cryptographically random 8-character alphanumeric code.
func GenerateCode() (string, error) {
	buf := make([]byte, CodeLen)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate login code: %w", err)
	}
	out := make([]byte, CodeLen)
	for i, b := range buf {
		out[i] = alphabet[b&0x1F]
	}
	return string(out), nil
}

// NormalizeCode strips spaces and separators and uppercases the input.
func NormalizeCode(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// HashCode computes the SHA-256 hex digest of a normalized token.
func HashCode(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func cooldownKey(email string) string {
	sum := sha256.Sum256([]byte(normalizeEmail(email)))
	return "auth:login_token:cooldown:" + hex.EncodeToString(sum[:16])
}

func emailWindowKey(email string) string {
	sum := sha256.Sum256([]byte(normalizeEmail(email)))
	return "auth:login_token:win:email:" + hex.EncodeToString(sum[:16])
}

func ipWindowKey(ip string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(ip)))
	return "auth:login_token:win:ip:" + hex.EncodeToString(sum[:16])
}

// RemainingCooldown returns the seconds remaining before another code may be sent to email.
func RemainingCooldown(ctx context.Context, email string) int {
	if normalizeEmail(email) == "" {
		return 0
	}
	untilUnix, ok, err := cache.Get[int64](ctx, cooldownKey(email))
	if err != nil || !ok {
		return 0
	}
	rem := int(untilUnix - time.Now().Unix())
	if rem < 0 {
		return 0
	}
	return rem
}

// CheckRateLimit verifies both the per-email resend cooldown and sliding window caps.
func CheckRateLimit(ctx context.Context, email, ip string) error {
	if rem := RemainingCooldown(ctx, email); rem > 0 {
		return &RateLimitError{
			RetryAfterSeconds: rem,
			Message:           fmt.Sprintf("Please wait %d seconds before requesting another sign-in code.", rem),
		}
	}

	now := time.Now().Unix()
	if bucket, ok, err := cache.Get[windowBucket](ctx, emailWindowKey(email)); err == nil && ok {
		if bucket.ResetUnix > now && bucket.Count >= emailWindowLimit {
			rem := int(bucket.ResetUnix - now)
			return &RateLimitError{
				RetryAfterSeconds: rem,
				Message:           "Too many sign-in code requests for this email. Please wait a few minutes and try again.",
			}
		}
	}

	if strings.TrimSpace(ip) != "" {
		if bucket, ok, err := cache.Get[windowBucket](ctx, ipWindowKey(ip)); err == nil && ok {
			if bucket.ResetUnix > now && bucket.Count >= ipWindowLimit {
				rem := int(bucket.ResetUnix - now)
				return &RateLimitError{
					RetryAfterSeconds: rem,
					Message:           "Too many sign-in code requests from your network. Please try again shortly.",
				}
			}
		}
	}

	return nil
}

// RecordSend starts the resend cooldown and increments per-email and per-IP counters.
func RecordSend(ctx context.Context, email, ip string, cooldownSeconds int) {
	if cooldownSeconds < 5 {
		cooldownSeconds = 60
	}
	now := time.Now()
	until := now.Add(time.Duration(cooldownSeconds) * time.Second)
	_ = cache.Put(ctx, cooldownKey(email), until.Unix(), time.Duration(cooldownSeconds)*time.Second)

	bumpBucket(ctx, emailWindowKey(email), now)
	if strings.TrimSpace(ip) != "" {
		bumpBucket(ctx, ipWindowKey(ip), now)
	}
}

func bumpBucket(ctx context.Context, key string, now time.Time) {
	bucket, ok, err := cache.Get[windowBucket](ctx, key)
	if err != nil || !ok || bucket.ResetUnix <= now.Unix() {
		bucket = windowBucket{
			Count:     1,
			ResetUnix: now.Add(rateLimitWindow).Unix(),
		}
		_ = cache.Put(ctx, key, bucket, rateLimitWindow)
		return
	}
	bucket.Count++
	ttl := time.Duration(bucket.ResetUnix-now.Unix()) * time.Second
	if ttl < time.Second {
		ttl = time.Second
	}
	_ = cache.Put(ctx, key, bucket, ttl)
}

// Issue invalidates any prior unused tokens for user and creates a fresh 8-char token.
func Issue(ctx context.Context, user *models.User, ttl time.Duration) (string, error) {
	if ttl < time.Minute {
		ttl = 10 * time.Minute
	}
	code, err := GenerateCode()
	if err != nil {
		return "", err
	}

	now := time.Now().UTC()
	_, _ = db.Table("login_tokens").
		WhereEq("user_id", user.ID).
		WhereNull("used_at").
		Update(ctx, db.Values{"used_at": now})

	rec := models.LoginToken{
		UserID:    user.ID,
		Email:     normalizeEmail(user.Email),
		TokenHash: HashCode(code),
		Attempts:  0,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}
	if err := model.Create(ctx, &rec); err != nil {
		return "", fmt.Errorf("store login token: %w", err)
	}
	return code, nil
}

// Verify checks rawCode against the latest active unused token for email.
func Verify(ctx context.Context, email, rawCode string) (*models.User, error) {
	normEmail := normalizeEmail(email)
	normCode := NormalizeCode(rawCode)
	if normEmail == "" || len(normCode) != CodeLen {
		return nil, ErrInvalidOrExpired
	}

	now := time.Now().UTC()
	rec, err := model.Query[models.LoginToken]().
		WhereEq("email", normEmail).
		WhereNull("used_at").
		OrderByDesc("created_at").
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, ErrInvalidOrExpired
		}
		return nil, err
	}

	if now.After(rec.ExpiresAt) {
		rec.UsedAt = &now
		_ = model.Save(ctx, &rec)
		return nil, ErrInvalidOrExpired
	}

	if rec.Attempts >= maxVerifyAttempts {
		rec.UsedAt = &now
		_ = model.Save(ctx, &rec)
		return nil, ErrTooManyAttempts
	}

	gotHash := HashCode(normCode)
	if subtle.ConstantTimeCompare([]byte(gotHash), []byte(rec.TokenHash)) != 1 {
		rec.Attempts++
		if rec.Attempts >= maxVerifyAttempts {
			rec.UsedAt = &now
			_ = model.Save(ctx, &rec)
			return nil, ErrTooManyAttempts
		}
		_ = model.Save(ctx, &rec)
		return nil, ErrInvalidOrExpired
	}

	rec.UsedAt = &now
	if err := model.Save(ctx, &rec); err != nil {
		return nil, err
	}

	user, err := model.Find[models.User](ctx, rec.UserID)
	if err != nil {
		return nil, ErrInvalidOrExpired
	}
	return &user, nil
}
