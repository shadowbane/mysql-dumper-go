package passkeys

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// WebAuthnUser adapts models.User + its persisted passkeys to webauthn.User.
type WebAuthnUser struct {
	User        models.User
	Credentials []webauthn.Credential
}

func (u *WebAuthnUser) WebAuthnID() []byte {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(u.User.ID))
	return buf[:]
}

func (u *WebAuthnUser) WebAuthnName() string        { return u.User.Email }
func (u *WebAuthnUser) WebAuthnDisplayName() string { return u.User.Name }
func (u *WebAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.Credentials
}

// ParseUserHandle decodes the 8-byte user handle produced by WebAuthnID().
func ParseUserHandle(handle []byte) (int64, error) {
	if len(handle) != 8 {
		return 0, fmt.Errorf("invalid passkey user handle length %d", len(handle))
	}
	return int64(binary.BigEndian.Uint64(handle)), nil
}

// LoadWebAuthnUser loads all stored WebAuthn credentials for user.
func LoadWebAuthnUser(ctx context.Context, user models.User) (*WebAuthnUser, error) {
	rows, err := model.Query[models.Passkey]().
		WhereEq("user_id", user.ID).
		OrderByDesc("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	creds := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(row.Data), &c); err == nil {
			creds = append(creds, c)
		}
	}
	return &WebAuthnUser{User: user, Credentials: creds}, nil
}

// NewWebAuthn constructs a *webauthn.WebAuthn bound to the current request host/origin
// (plus APP_URL if configured) so passkeys work seamlessly behind Herd HTTPS proxy,
// localhost dev, and production domains.
func NewWebAuthn(r *web.Request) (*webauthn.WebAuthn, error) {
	appCfg := config.From(r)
	appName := strings.TrimSpace(appCfg.App.Name)
	if appName == "" {
		appName = "DB Dumper"
	}

	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(r.Host)
	}
	if idx := strings.IndexByte(host, ','); idx > 0 {
		host = strings.TrimSpace(host[:idx])
	}

	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if idx := strings.IndexByte(proto, ','); idx > 0 {
		proto = strings.TrimSpace(proto[:idx])
	}
	if proto == "" {
		if r.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}

	rpID := stripPort(host)
	origins := []string{}
	addOrigin := func(o string) {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "" {
			return
		}
		for _, existing := range origins {
			if existing == o {
				return
			}
		}
		origins = append(origins, o)
	}

	if host != "" {
		addOrigin(proto + "://" + host)
	}
	if originHeader := strings.TrimSpace(r.Header.Get("Origin")); originHeader != "" {
		if u, err := url.Parse(originHeader); err == nil && stripPort(u.Host) == rpID {
			addOrigin(u.Scheme + "://" + u.Host)
		}
	}
	if appURL := strings.TrimSpace(appCfg.App.URL); appURL != "" {
		if u, err := url.Parse(appURL); err == nil && u.Host != "" {
			if rpID == "" {
				rpID = stripPort(u.Host)
			}
			if stripPort(u.Host) == rpID {
				addOrigin(u.Scheme + "://" + u.Host)
			}
		}
	}
	if rpID == "" {
		rpID = "localhost"
		addOrigin("http://localhost")
	}

	return webauthn.New(&webauthn.Config{
		RPDisplayName: appName,
		RPID:          rpID,
		RPOrigins:     origins,
	})
}

func EncodeCredentialID(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

func StoreCredential(ctx context.Context, userID int64, name string, cred *webauthn.Credential) (*models.Passkey, error) {
	encoded, err := json.Marshal(cred)
	if err != nil {
		return nil, fmt.Errorf("marshal passkey credential: %w", err)
	}
	now := time.Now().UTC()
	pk := models.Passkey{
		UserID:         userID,
		Name:           strings.TrimSpace(name),
		CredentialID:   EncodeCredentialID(cred.ID),
		Data:           string(encoded),
		BackupEligible: cred.Flags.BackupEligible,
		BackupState:    cred.Flags.BackupState,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := model.Create(ctx, &pk); err != nil {
		return nil, err
	}
	return &pk, nil
}

func TouchCredential(ctx context.Context, userID int64, cred *webauthn.Credential) error {
	pk, err := model.Query[models.Passkey]().
		WhereEq("user_id", userID).
		WhereEq("credential_id", EncodeCredentialID(cred.ID)).
		First(ctx)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	pk.Data = string(encoded)
	pk.BackupEligible = cred.Flags.BackupEligible
	pk.BackupState = cred.Flags.BackupState
	pk.LastUsedAt = &now
	pk.UpdatedAt = now
	return model.Save(ctx, &pk)
}

func stripPort(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}
