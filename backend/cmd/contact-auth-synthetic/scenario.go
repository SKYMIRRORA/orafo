package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strconv"

	"orafo/internal/domain"
)

type apiClient struct {
	base   string
	client *http.Client
	csrf   string
}

func newAPIClient(base string) *apiClient {
	jar, _ := cookiejar.New(nil)
	return &apiClient{base: base, client: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (c *apiClient) call(ctx context.Context, method, path string, body any, status int) (domain.Row, *http.Response, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, nil, errors.New("encode-synthetic-request")
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1"+path, reader)
	if err != nil {
		return nil, nil, errors.New("create-synthetic-request")
	}
	request.Header.Set("Content-Type", "application/json")
	if c.csrf != "" && method != "GET" {
		request.Header.Set("X-CSRF-Token", c.csrf)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return nil, nil, errors.New("synthetic-api-transport")
	}
	defer response.Body.Close()
	var row domain.Row
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&row) != nil {
		return nil, response, errors.New("synthetic-api-json")
	}
	if response.StatusCode != status {
		return nil, response, errors.New("unexpected-api-status-" + strconv.Itoa(response.StatusCode))
	}
	return row, response, nil
}
func (c *apiClient) login(ctx context.Context, credentials account) error {
	row, _, err := c.call(ctx, "POST", "/auth/login", domain.Row{"name": credentials.Name, "password": credentials.Password}, 200)
	if err == nil {
		c.csrf = domain.String(row, "csrfToken")
		if c.csrf == "" {
			return errors.New("missing-csrf")
		}
	}
	return err
}

func (f *fixture) scenario(ctx context.Context) error {
	admin, ordinary := newAPIClient(f.localURL), newAPIClient(f.localURL)
	runStep := func(name string, action func() error) error {
		if action() != nil {
			return errors.New(name)
		}
		f.report.Checks = append(f.report.Checks, check{Name: name, Passed: true})
		return nil
	}
	var emailLogin, phoneLogin *apiClient
	for _, step := range []struct {
		name   string
		action func() error
	}{
		{"password-login-real-session-and-csrf", func() error {
			if err := admin.login(ctx, f.private.Accounts["admin"]); err != nil {
				return err
			}
			row, _, err := admin.call(ctx, "GET", "/auth/session", nil, 200)
			if err != nil || row["developer"] != true {
				return errors.New("admin-session")
			}
			return ordinary.login(ctx, f.private.Accounts["ordinary"])
		}},
		{"workspace-owner-cannot-change-global-login-and-csrf-required", func() error {
			if _, _, err := ordinary.call(ctx, "GET", "/auth/login-settings", nil, 403); err != nil {
				return err
			}
			token := admin.csrf
			admin.csrf = ""
			_, _, err := admin.call(ctx, "PUT", "/auth/login-settings", domain.Row{"expectedRevision": 1, "emailEnabled": true, "phoneEnabled": false}, 403)
			admin.csrf = token
			return err
		}},
		{"enable-email-only-after-native-sender-ready", func() error {
			if err := f.setMethods(ctx, admin, true, false); err != nil {
				return err
			}
			row, _, err := admin.call(ctx, "GET", "/auth/methods", nil, 200)
			if err != nil || row["email"] != true || row["phone"] != false {
				return errors.New("email-channel")
			}
			return nil
		}},
		{"email-binding-over-real-tls-smtp-with-password-proof", func() error {
			if _, _, err := admin.call(ctx, "POST", "/auth/contacts/code", domain.Row{"method": "email", "address": "synthetic-admin@example.invalid", "password": "intentionally-wrong-password"}, 400); err != nil {
				return err
			}
			if _, _, err := admin.call(ctx, "GET", "/auth/session", nil, 200); err != nil {
				return err
			}
			return f.bind(ctx, admin, "email", "synthetic-admin@example.invalid")
		}},
		{"email-code-login-and-single-consumption", func() error {
			if err := f.advanceCooldown(ctx); err != nil {
				return err
			}
			var err error
			emailLogin, err = f.loginCode(ctx, "email", "synthetic-admin@example.invalid")
			return err
		}},
		{"phone-binding-and-login-over-real-https-sms-relay", func() error {
			if err := f.setMethods(ctx, admin, true, true); err != nil {
				return err
			}
			if err := f.bind(ctx, admin, "phone", "+12025550147"); err != nil {
				return err
			}
			if err := f.advanceCooldown(ctx); err != nil {
				return err
			}
			var err error
			phoneLogin, err = f.loginCode(ctx, "phone", "+12025550147")
			return err
		}},
		{"unbound-address-delivery-does-not-register-or-link", func() error {
			client := newAPIClient(f.localURL)
			receipt, message, err := f.requestCode(ctx, client, "/auth/code/request", "email", "unlinked@example.invalid", "login", "")
			if err != nil {
				return err
			}
			if _, _, err = client.call(ctx, "POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": message.Code}, 401); err != nil {
				return err
			}
			var count int
			if f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count) != nil || count != 2 {
				return errors.New("unexpected-user-registration")
			}
			return nil
		}},
		{"expired-code-rejected-without-new-session", func() error {
			if err := f.advanceCooldown(ctx); err != nil {
				return err
			}
			client := newAPIClient(f.localURL)
			receipt, message, err := f.requestCode(ctx, client, "/auth/code/request", "email", "synthetic-admin@example.invalid", "login", "")
			if err != nil {
				return err
			}
			if _, err = f.store.Pool.Exec(ctx, `UPDATE auth_contact_codes SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, receipt["challengeId"]); err != nil {
				return err
			}
			_, _, err = client.call(ctx, "POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": message.Code}, 401)
			return err
		}},
		{"closing-and-reopening-does-not-resurrect-original-code", func() error {
			if err := f.advanceCooldown(ctx); err != nil {
				return err
			}
			client := newAPIClient(f.localURL)
			receipt, message, err := f.requestCode(ctx, client, "/auth/code/request", "email", "synthetic-admin@example.invalid", "login", "")
			if err != nil {
				return err
			}
			if err = f.setMethods(ctx, admin, false, false); err != nil {
				return err
			}
			if _, _, err = client.call(ctx, "POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": message.Code}, 401); err != nil {
				return err
			}
			if err = f.setMethods(ctx, admin, true, true); err != nil {
				return err
			}
			if _, _, err = client.call(ctx, "POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": message.Code}, 401); err != nil {
				return err
			}
			return f.setMethods(ctx, admin, false, false)
		}},
		{"existing-sessions-and-password-fallback-survive-channel-close", func() error {
			for _, client := range []*apiClient{emailLogin, phoneLogin} {
				if client == nil {
					return errors.New("missing-code-session")
				}
				if _, _, err := client.call(ctx, "GET", "/auth/session", nil, 200); err != nil {
					return err
				}
			}
			fallback := newAPIClient(f.localURL)
			if err := fallback.login(ctx, f.private.Accounts["admin"]); err != nil {
				return err
			}
			_, _, err := admin.call(ctx, "POST", "/auth/contacts/phone/remove", domain.Row{"password": f.private.Accounts["admin"].Password}, 200)
			return err
		}},
		{"native-protocol-tls-and-delivery-receipts", func() error {
			counts := f.sinks.Counts()
			if counts.SMTPMessages < 5 || counts.SMSTransactions < 2 || counts.SMTPAuthentications != counts.SMTPMessages || counts.MinimumTLSVersion < 0x0303 {
				return errors.New("native-delivery-not-proven")
			}
			return nil
		}},
	} {
		if err := runStep(step.name, step.action); err != nil {
			return err
		}
	}
	return nil
}

func (f *fixture) advanceCooldown(ctx context.Context) error {
	_, err := f.store.Pool.Exec(ctx, `UPDATE auth_contact_limits SET window_start=clock_timestamp()-interval '2 days',last_hit=clock_timestamp()-interval '2 days' WHERE key LIKE 'send:%'`)
	return err
}
func (f *fixture) setMethods(ctx context.Context, admin *apiClient, email, phone bool) error {
	row, _, err := admin.call(ctx, "GET", "/auth/login-settings", nil, 200)
	if err != nil {
		return err
	}
	_, _, err = admin.call(ctx, "PUT", "/auth/login-settings", domain.Row{"expectedRevision": row["revision"], "emailEnabled": email, "phoneEnabled": phone}, 200)
	return err
}
func (f *fixture) requestCode(ctx context.Context, client *apiClient, path, method, address, purpose, password string) (domain.Row, mailboxMessage, error) {
	before := f.sinks.Counts()
	after := before.SMTPMessages + before.SMSTransactions
	body := domain.Row{"method": method, "address": address}
	if purpose == "bind" {
		body["password"] = password
	}
	receipt, _, err := client.call(ctx, "POST", path, body, 200)
	if err != nil {
		return nil, mailboxMessage{}, err
	}
	if _, exists := receipt["code"]; exists {
		return nil, mailboxMessage{}, errors.New("public-code-leak")
	}
	if _, exists := receipt["address"]; exists {
		return nil, mailboxMessage{}, errors.New("public-address-leak")
	}
	message, ok := f.sinks.Read(method, address, purpose, after)
	if !ok {
		return nil, mailboxMessage{}, errors.New("local-protocol-message-missing")
	}
	return receipt, message, nil
}
func (f *fixture) bind(ctx context.Context, client *apiClient, method, address string) error {
	receipt, message, err := f.requestCode(ctx, client, "/auth/contacts/code", method, address, "bind", f.private.Accounts["admin"].Password)
	if err != nil {
		return err
	}
	_, _, err = client.call(ctx, "POST", "/auth/contacts", domain.Row{"challengeId": receipt["challengeId"], "code": message.Code}, 200)
	return err
}
func (f *fixture) loginCode(ctx context.Context, method, address string) (*apiClient, error) {
	client := newAPIClient(f.localURL)
	receipt, message, err := f.requestCode(ctx, client, "/auth/code/request", method, address, "login", "")
	if err != nil {
		return nil, err
	}
	row, response, err := client.call(ctx, "POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": message.Code}, 200)
	if err != nil {
		return nil, err
	}
	client.csrf = domain.String(row, "csrfToken")
	if client.csrf == "" {
		return nil, errors.New("code-session-csrf-missing")
	}
	cookies := response.Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].MaxAge != int(30*24*60*60) {
		return nil, errors.New("code-session-cookie-policy")
	}
	if _, _, err = client.call(ctx, "POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": message.Code}, 401); err != nil {
		return nil, err
	}
	return client, nil
}
