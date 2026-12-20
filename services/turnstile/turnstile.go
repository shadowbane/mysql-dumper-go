package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"app/services/backupconfig"
)

const defaultVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

type siteVerifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

// Verify checks a Cloudflare Turnstile response token against siteverify.
// When Turnstile is disabled in configuration, Verify returns nil immediately.
func Verify(ctx context.Context, cfg backupconfig.TurnstileConfig, token, remoteIP string) error {
	if !cfg.Enabled {
		return nil
	}
	if strings.TrimSpace(cfg.SecretKey) == "" {
		return errors.New("Turnstile is enabled but auth.turnstile.secret_key is not configured.")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("Please complete the security check before continuing.")
	}

	endpoint := strings.TrimSpace(cfg.VerifyURL)
	if endpoint == "" {
		endpoint = defaultVerifyURL
	}

	form := url.Values{}
	form.Set("secret", cfg.SecretKey)
	form.Set("response", token)
	if ip := strings.TrimSpace(remoteIP); ip != "" {
		form.Set("remoteip", ip)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build turnstile request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Could not verify the security check right now. Please try again.")
	}
	defer resp.Body.Close()

	var parsed siteVerifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return errors.New("Could not verify the security check right now. Please try again.")
	}
	if !parsed.Success {
		return errors.New("The security check failed or expired. Please try again.")
	}
	return nil
}
