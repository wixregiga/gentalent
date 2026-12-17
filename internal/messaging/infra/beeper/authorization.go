package beeper

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const loginRedirect = "http://127.0.0.1/gentalent"

func Authorize(ctx context.Context, baseURL string, save func(string) error) error {
	base, err := localURL(baseURL)
	if err != nil {
		return err
	}
	var registration struct {
		ID string `json:"client_id"`
	}
	err = oauthPost(ctx, base, "register", map[string]any{
		"client_name": "GenTalent", "redirect_uris": []string{loginRedirect},
		"scope": "read write", "token_endpoint_auth_method": "none",
	}, &registration)
	if err != nil {
		return err
	}
	if registration.ID == "" {
		return errors.New("Beeper did not register GenTalent")
	}

	verifier := rand.Text() + rand.Text()
	digest := sha256.Sum256([]byte(verifier))
	state := rand.Text()
	var approval struct{ Code, State, Error string }
	err = oauthPost(ctx, base, "authorize/callback", map[string]any{
		"mode": "oauth2", "clientInfo": map[string]string{"name": "GenTalent", "clientID": registration.ID},
		"scopes": []string{"read", "write"}, "state": state, "redirectUri": loginRedirect,
		"codeChallenge": base64.RawURLEncoding.EncodeToString(digest[:]), "codeChallengeMethod": "S256",
	}, &approval)
	if err != nil {
		return err
	}
	if approval.Error != "" || approval.Code == "" || approval.State != state {
		return errors.New("Beeper approval was declined, expired or did not match this request. Run beeper-login again")
	}
	var token struct {
		Access  string `json:"access_token"`
		Type    string `json:"token_type"`
		Scope   string
		Expires *int64 `json:"expires_in"`
	}
	err = oauthPost(ctx, base, "token", url.Values{
		"client_id": {registration.ID}, "grant_type": {"authorization_code"},
		"redirect_uri": {loginRedirect}, "code": {approval.Code}, "code_verifier": {verifier},
	}, &token)
	if err != nil {
		return err
	}
	scopes := strings.Fields(token.Scope)
	switch {
	case token.Access == "":
		return errors.New("Beeper did not issue a token")
	case token.Expires != nil:
		err = errors.New("Beeper issued a temporary token. Run beeper-login again and set Expires in to Never")
	case !strings.EqualFold(token.Type, "Bearer") || !slices.Contains(scopes, "read") || !slices.Contains(scopes, "write"):
		err = errors.New("Beeper did not grant read and write access. Run beeper-login again and turn on Allow sensitive actions")
	default:
		err = save(token.Access)
	}
	if err != nil {
		revoke := url.Values{"token": {token.Access}, "token_type_hint": {"access_token"}}
		if revokeErr := oauthPost(ctx, base, "revoke", revoke, nil); revokeErr != nil {
			return errors.Join(err, fmt.Errorf("remove the unused grant in Approved connections: %w", revokeErr))
		}
	}
	return err
}

func oauthPost(ctx context.Context, base *url.URL, step string, input, output any) error {
	var body io.Reader
	contentType := "application/json"
	if form, ok := input.(url.Values); ok {
		contentType = "application/x-www-form-urlencoded"
		body = strings.NewReader(form.Encode())
	} else {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("oauth", step).String(), body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "GenTalent/0.1")
	timeout := requestTimeout
	if step == "authorize/callback" {
		timeout = 3 * time.Minute
	}
	res, err := httpClient(&net.Dialer{Timeout: requestTimeout}, timeout).Do(req)
	if err != nil {
		return fmt.Errorf("Beeper OAuth %s: %w", step, err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Beeper OAuth %s returned HTTP %d", step, res.StatusCode)
	}
	if output == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(output); err != nil {
		return fmt.Errorf("Beeper OAuth %s returned an invalid response", step)
	}
	return nil
}
