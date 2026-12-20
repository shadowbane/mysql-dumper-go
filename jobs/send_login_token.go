package jobs

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/queue"

	"app/services"
	"app/services/mailer"
	"app/services/queuestatus"
)

// SendLoginTokenEmail delivers a passwordless 8-character sign-in code asynchronously
// on the queue. The token is encrypted via ML-KEM-1024 in the job payload so plaintext
// login codes are never stored in Redis or database queue tables.
type SendLoginTokenEmail struct {
	ToEmail        string `json:"to_email"`
	UserName       string `json:"user_name"`
	EncryptedToken string `json:"encrypted_token"`
	TTLMinutes     int    `json:"ttl_minutes"`
}

func (SendLoginTokenEmail) JobOptions() queue.Options {
	return queue.Options{
		Queue:   queuestatus.QueueMail,
		Tries:   3,
		Backoff: []time.Duration{5 * time.Second, 15 * time.Second},
		Timeout: 30 * time.Second,
	}
}

func (j SendLoginTokenEmail) Handle(ctx context.Context) error {
	svc := services.From(ctx)
	bcfg := svc.ResolveConfig(ctx)

	token, err := svc.Vault.DecryptString(j.EncryptedToken)
	if err != nil {
		return queue.Fail(fmt.Errorf("decrypt login token payload: %w", err))
	}

	appName := config.From(ctx).App.Name
	msg := mailer.BuildLoginTokenEmail(appName, j.ToEmail, j.UserName, token, j.TTLMinutes)

	sendFn := svc.SendMailFunc
	if sendFn == nil {
		sendFn = mailer.Send
	}
	return sendFn(ctx, bcfg.Mail, msg)
}
