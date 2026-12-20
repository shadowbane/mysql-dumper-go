package phpsession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/redis"
	"go.laravel.com/session"

	"github.com/shadowbane/laravel-go-phpsession/internal/php"
)

// Store is a session.Store that keeps sessions in Redis exactly as a PHP
// Laravel app's redis session driver does, so both apps share them.
//
// It extends Laravel Go's own Redis session store (go.laravel.com/redis
// SessionStore), which does the Redis work: key prefix, TTL, and SET XX so a
// session destroyed mid-request isn't revived. Store only translates between
// Laravel Go's payload and PHP's format around it.
type Store struct {
	// KeyPrefix is REDIS_PREFIX followed by CACHE_PREFIX of the PHP app.
	KeyPrefix string
	// Connection is the Laravel Go Redis connection name.
	Connection string
	// Lifetime is SESSION_LIFETIME.
	Lifetime time.Duration
	// Encrypt is SESSION_ENCRYPT. Laravel Go encrypts the payload it hands
	// the store with the same flag, so the store unwraps and rewraps it.
	Encrypt bool
	// Guard is the PHP auth guard mapped to Laravel Go's guard (web).
	Guard string
	// AppKey is APP_KEY as written in .env (PHP signs password_hash_<guard>
	// with this exact string).
	AppKey string
	// FindUser returns the password hash of the user with id.
	FindUser func(ctx context.Context, id string) (passwordHash string, found bool, err error)
	// Logger receives warnings about sessions Go cannot read. nil uses
	// slog.Default().
	Logger *slog.Logger
}

var _ session.Store = (*Store)(nil)

func (s *Store) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}

	return slog.Default()
}

// redis returns Laravel Go's Redis session store for the configured
// connection; it holds the PHP-format bytes.
func (s *Store) redis(ctx context.Context) *redis.SessionStore {
	return redis.NewSessionStore(redis.Connection(ctx, s.Connection), s.KeyPrefix, s.Lifetime)
}

func (s *Store) translator(ctx context.Context, enc *crypt.Encrypter) translator {
	return translator{
		guard:  s.Guard,
		appKey: s.AppKey,
		goKeys: enc.Keys(),
		find: func(id string) (user, error) {
			if s.FindUser == nil {
				return user{}, nil
			}
			pw, found, err := s.FindUser(ctx, id)

			return user{found: found, password: pw}, err
		},
	}
}

// Read loads the PHP session and returns it as Laravel Go's payload. A
// session Go cannot decode reads as no session: the visitor is a guest here,
// and Write and Destroy leave that session alone.
func (s *Store) Read(ctx context.Context, id string) ([]byte, error) {
	stored, err := s.redis(ctx).Read(ctx, id)
	if err != nil || stored == nil {
		return nil, err
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return nil, err
	}

	attrs, err := decodeStored(stored, s.Encrypt, enc)
	if err != nil {
		s.logger().WarnContext(ctx, "phpsession: can't read PHP session, treating the request as a guest", "error", err)

		return nil, nil
	}
	p, err := s.translator(ctx, enc).fromPHP(attrs)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if s.Encrypt {
		return []byte(enc.EncryptString(string(encoded))), nil
	}

	return encoded, nil
}

// current reads the session as Redis holds it now. ok is false when it holds
// a PHP session Go can't read, which Store must leave alone.
func (s *Store) current(ctx context.Context, store *redis.SessionStore, enc *crypt.Encrypter, id string) (attrs *php.Array, ok bool, err error) {
	stored, err := store.Read(ctx, id)
	if err != nil || stored == nil {
		return nil, err == nil, err
	}
	if attrs, err = decodeStored(stored, s.Encrypt, enc); err != nil {
		s.logger().WarnContext(ctx, "phpsession: leaving alone a PHP session Go can't read", "error", err)

		return nil, false, nil
	}

	return attrs, true, nil
}

// Write stores Laravel Go's payload in the PHP format, merged with what Redis
// holds now (see translator.toPHP): attributes Go didn't change keep their
// original bytes, and changes PHP made meanwhile are kept.
func (s *Store) Write(ctx context.Context, id string, encoded []byte, write session.Write) error {
	enc, err := crypt.From(ctx)
	if err != nil {
		return err
	}
	if s.Encrypt {
		plain, err := enc.DecryptString(string(encoded))
		if err != nil {
			return fmt.Errorf("phpsession: decrypt Laravel Go payload: %w", err)
		}
		encoded = []byte(plain)
	}
	p, err := decodePayload(encoded)
	if err != nil {
		return fmt.Errorf("phpsession: decode Laravel Go payload: %w", err)
	}

	store := s.redis(ctx)
	current, ok, err := s.current(ctx, store, enc, id)
	if err != nil || !ok {
		return err
	}
	attrs, err := s.translator(ctx, enc).toPHP(p, current)
	if err != nil {
		return err
	}
	value, err := encodeStored(attrs, s.Encrypt, enc)
	if err != nil {
		return err
	}

	return store.Write(ctx, id, value, write)
}

// Destroy deletes the session, as PHP's handler does, unless it holds a PHP
// session Go can't read: that one belongs to PHP alone.
func (s *Store) Destroy(ctx context.Context, id string) error {
	enc, err := crypt.From(ctx)
	if err != nil {
		return err
	}
	store := s.redis(ctx)
	if _, ok, err := s.current(ctx, store, enc, id); err != nil || !ok {
		return err
	}

	return store.Destroy(ctx, id)
}

// decodeStored reverses what PHP's redis session handler stores:
//
//	serialize( SESSION_ENCRYPT ? encrypt(serialize($attrs)) : serialize($attrs) )
//
// The outer serialize() is the cache store's, and encrypt() serializes its
// argument once more before encrypting it.
func decodeStored(stored []byte, encrypted bool, enc *crypt.Encrypter) (*php.Array, error) {
	outer, err := php.Decode(stored)
	if err != nil {
		return nil, err
	}
	s, ok := outer.(string)
	if !ok {
		return nil, fmt.Errorf("phpsession: stored value is a %T, not a string", outer)
	}

	if encrypted {
		plain, err := enc.DecryptString(s)
		if err != nil {
			return nil, fmt.Errorf("phpsession: decrypt: %w", err)
		}
		inner, err := php.Decode([]byte(plain))
		if err != nil {
			return nil, err
		}
		if s, ok = inner.(string); !ok {
			return nil, fmt.Errorf("phpsession: decrypted value is a %T, not a string", inner)
		}
	}

	if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
		return nil, errors.New("phpsession: JSON session serialization is not supported yet (set session.serialization to php)")
	}
	attrs, err := php.Decode([]byte(s))
	if err != nil {
		return nil, err
	}
	a, ok := attrs.(*php.Array)
	if !ok {
		return nil, fmt.Errorf("phpsession: session is a %T, not an array", attrs)
	}

	return a, nil
}

// encodeStored is the inverse of decodeStored.
func encodeStored(attrs *php.Array, encrypted bool, enc *crypt.Encrypter) ([]byte, error) {
	serialized, err := php.Encode(attrs)
	if err != nil {
		return nil, err
	}
	if encrypted {
		serialized = []byte(enc.EncryptString(string(php.EncodeString(string(serialized)))))
	}

	return php.EncodeString(string(serialized)), nil
}
