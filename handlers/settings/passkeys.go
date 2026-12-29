package settings

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services/activitylog"
	"app/services/passkeys"
)

const sessionPasskeyRegister = "passkey_register_session"

type StorePasskeyForm struct {
	Name       string `json:"name"`
	Credential string `json:"credential"`
}

func (f *StorePasskeyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Credential, rule.Required),
	)
}

type RenamePasskeyForm struct {
	Name string `json:"name"`
}

func (f *RenamePasskeyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
	)
}

func ShowPasskeys(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	list, err := model.Query[models.Passkey]().
		WhereEq("user_id", user.ID).
		OrderByDesc("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if list == nil {
		list = []models.Passkey{}
	}
	return inertia.Render("settings/passkeys", inertia.Props{
		"passkeys": list,
	})
}

func PasskeyRegisterOptions(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	waUser, err := passkeys.LoadWebAuthnUser(r, *user)
	if err != nil {
		return web.JSON(map[string]any{"message": "Unable to load existing passkeys."}).WithStatus(http.StatusInternalServerError)
	}

	wa, err := passkeys.NewWebAuthn(r)
	if err != nil {
		slog.ErrorContext(r, "failed to initialize webauthn for registration", "error", err)
		return web.JSON(map[string]any{"message": "Unable to initialize passkey registration."}).WithStatus(http.StatusInternalServerError)
	}

	exclusions := make([]protocol.CredentialDescriptor, 0, len(waUser.Credentials))
	for _, c := range waUser.Credentials {
		exclusions = append(exclusions, c.Descriptor())
	}

	creation, sessData, err := wa.BeginRegistration(
		waUser,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationPreferred,
		}),
		webauthn.WithExclusions(exclusions),
	)
	if err != nil {
		slog.ErrorContext(r, "failed to begin passkey registration", "error", err)
		return web.JSON(map[string]any{"message": "Unable to start passkey registration."}).WithStatus(http.StatusInternalServerError)
	}

	encoded, err := json.Marshal(sessData)
	if err != nil {
		return web.JSON(map[string]any{"message": "Unable to save registration challenge."}).WithStatus(http.StatusInternalServerError)
	}
	r.Session().Put(sessionPasskeyRegister, string(encoded))

	return web.JSON(creation.Response)
}

func StorePasskey(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	form, err := r.Validate[StorePasskeyForm]()
	if err != nil {
		return web.Fail(err)
	}

	rawSess, ok := r.Session().Get(sessionPasskeyRegister).(string)
	r.Session().Forget(sessionPasskeyRegister)
	if !ok || rawSess == "" {
		return web.Back().WithError("credential", "Passkey registration challenge expired. Please try again.")
	}

	var sessData webauthn.SessionData
	if err := json.Unmarshal([]byte(rawSess), &sessData); err != nil {
		return web.Back().WithError("credential", "Passkey registration challenge is invalid.")
	}

	parsedResp, err := protocol.ParseCredentialCreationResponseBody(strings.NewReader(form.Credential))
	if err != nil {
		return web.Back().WithError("credential", "Could not parse passkey response.")
	}

	waUser, err := passkeys.LoadWebAuthnUser(r, *user)
	if err != nil {
		return web.Fail(err)
	}

	wa, err := passkeys.NewWebAuthn(r)
	if err != nil {
		return web.Back().WithError("credential", "Passkey verification is currently unavailable.")
	}

	cred, err := wa.CreateCredential(waUser, sessData, parsedResp)
	if err != nil {
		slog.WarnContext(r, "passkey registration verification failed", "user_id", user.ID, "error", err)
		return web.Back().WithError("credential", "Could not verify the passkey. Please try again.")
	}

	pk, err := passkeys.StoreCredential(r, user.ID, form.Name, cred)
	if err != nil {
		return web.Back().WithError("credential", "Could not save passkey (it may already be registered).")
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "account",
		Event:       "passkey_added",
		Description: "Added passkey " + pk.Name,
		SubjectType: "Passkey",
		SubjectID:   pk.ID,
		Properties:  map[string]any{"name": pk.Name},
	})

	return web.Redirect("/account-settings/passkeys").With("success", "Passkey added successfully. You can now use it to sign in without an email code.")
}

func RenamePasskey(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	form, err := r.Validate[RenamePasskeyForm]()
	if err != nil {
		return web.Fail(err)
	}

	pk, err := model.Find[models.Passkey](r, r.PathValue("passkey"))
	if err != nil || pk.UserID != user.ID {
		return web.Abort(http.StatusNotFound)
	}

	pk.Name = strings.TrimSpace(form.Name)
	pk.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, &pk); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "account",
		Event:       "passkey_renamed",
		Description: "Renamed passkey to " + pk.Name,
		SubjectType: "Passkey",
		SubjectID:   pk.ID,
		Properties:  map[string]any{"name": pk.Name},
	})
	return web.Redirect("/account-settings/passkeys").With("success", "Passkey renamed.")
}

func DestroyPasskey(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	pk, err := model.Find[models.Passkey](r, r.PathValue("passkey"))
	if err != nil || pk.UserID != user.ID {
		return web.Abort(http.StatusNotFound)
	}
	if err := model.Delete(r, &pk); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "account",
		Event:       "passkey_deleted",
		Description: "Removed passkey " + pk.Name,
		SubjectType: "Passkey",
		SubjectID:   pk.ID,
		Properties:  map[string]any{"name": pk.Name},
	})
	return web.Redirect("/account-settings/passkeys").With("success", "Passkey removed.")
}
