package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBeeperLoginProtectsSavedTokenUntilVerified(t *testing.T) {
	for _, outcome := range []string{"approved", "declined", "wrong state", "expires", "read only", "wrong group", "exchange failed"} {
		t.Run(outcome, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "beeper.token")
			if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
				t.Fatal(err)
			}
			var challenge atomic.Value
			var revoked atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "POST /oauth/register":
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, `{"client_id":"registered"}`)
				case "POST /oauth/authorize/callback":
					var request struct {
						ClientInfo                                struct{ ClientID, Name string }
						Scopes                                    []string
						CodeChallenge, CodeChallengeMethod, State string
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
						request.ClientInfo.ClientID != "registered" || request.ClientInfo.Name != "GenTalent" ||
						strings.Join(request.Scopes, " ") != "read write" ||
						request.CodeChallengeMethod != "S256" || request.State == "" {
						t.Error("invalid approval request")
					}
					challenge.Store(request.CodeChallenge)
					if outcome == "declined" {
						fmt.Fprint(w, `{"error":"access_denied"}`)
						return
					}
					if outcome == "wrong state" {
						request.State = "other"
					}
					fmt.Fprintf(w, `{"state":%q,"code":"private-code"}`, request.State)
				case "POST /oauth/token":
					if outcome == "wrong state" || outcome == "declined" {
						t.Error("exchanged unapproved code")
					}
					verifier := r.PostFormValue("code_verifier")
					digest := sha256.Sum256([]byte(verifier))
					if len(verifier) < 43 || base64.RawURLEncoding.EncodeToString(digest[:]) != challenge.Load() ||
						r.PostFormValue("code") != "private-code" || r.PostFormValue("client_id") != "registered" ||
						r.PostFormValue("grant_type") != "authorization_code" {
						t.Error("invalid PKCE exchange")
					}
					if outcome == "exchange failed" {
						http.Error(w, "private-code", 400)
						return
					}
					reply := map[string]any{"access_token": "private-token", "scope": "write read", "token_type": "Bearer"}
					if outcome == "expires" {
						reply["expires_in"] = 2592000
					}
					if outcome == "read only" {
						reply["scope"] = "read"
					}
					json.NewEncoder(w).Encode(reply)
				case "POST /oauth/revoke":
					if r.PostFormValue("token") != "private-token" || revoked.Swap(true) {
						t.Error("expected one revocation of the unused grant")
					}
				case "GET /v1/chats/group-chat":
					if r.Header.Get("Authorization") != "Bearer private-token" {
						t.Error("did not check the new credential")
					}
					if outcome == "wrong group" {
						fmt.Fprint(w, verifiedChat)
						return
					}
					fmt.Fprintf(w, `{"id":"group-chat","accountID":"test-account","type":"group","participants":{"items":[{"id":%q},{"id":%q}],"hasMore":false}}`, blairID, caseyID)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			config := writeConfig(t, dir, func(v map[string]any) { v["beeper_url"] = server.URL; v["token_file"] = path })
			code, out, errs := gentalent(t, "--config", config, "beeper-login")
			if strings.Contains(out+errs, "private-") {
				t.Fatal("leaked credential")
			}
			unused := outcome == "read only" || outcome == "expires" || outcome == "wrong group"
			if revoked.Load() != unused {
				t.Error("only a newly issued, unusable token should be revoked")
			}
			want := "previous"
			if outcome == "approved" {
				want = "private-token"
			}
			got, err := os.ReadFile(path)
			if (code == 0) != (outcome == "approved") || string(got) != want || err != nil {
				t.Fatalf("login status %d, saved correctly %t, %v %s", code, string(got) == want, err, errs)
			}
		})
	}
}
