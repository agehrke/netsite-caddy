package netsite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/libdns/libdns"
	libdnsnetsite "github.com/libdns/netsite"
)

func TestUnmarshalCaddyfile(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantToken string
		wantErr   bool
	}{
		{name: "inline token", input: `netsite abc`, wantToken: "abc"},
		{name: "token in block", input: "netsite {\n api_token abc\n}", wantToken: "abc"},
		{name: "placeholder is kept", input: `netsite {env.TOKEN}`, wantToken: "{env.TOKEN}"},

		{name: "no token", input: `netsite`, wantErr: true},
		{name: "empty block", input: "netsite {\n}", wantErr: true},
		{name: "api_token without value", input: "netsite {\n api_token\n}", wantErr: true},
		{name: "too many arguments", input: `netsite abc def`, wantErr: true},
		{name: "too many arguments in block", input: "netsite {\n api_token abc def\n}", wantErr: true},
		{name: "token given twice", input: "netsite abc {\n api_token def\n}", wantErr: true},
		{name: "unknown option", input: "netsite abc {\n nope x\n}", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Provider{new(libdnsnetsite.Provider)}
			err := p.UnmarshalCaddyfile(caddyfile.NewTestDispenser(tt.input))
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && p.Provider.APIToken != tt.wantToken {
				t.Errorf("token = %q, want %q", p.Provider.APIToken, tt.wantToken)
			}
		})
	}
}

func TestProvision(t *testing.T) {
	t.Setenv("NETSITE_TEST_TOKEN", "from-env")
	tests := []struct {
		name    string
		token   string
		want    string
		wantErr bool
	}{
		{name: "literal token", token: "abc", want: "abc"},
		{name: "environment placeholder", token: "{env.NETSITE_TEST_TOKEN}", want: "from-env"},
		{name: "unset environment variable", token: "{env.NETSITE_TEST_NOT_SET}", wantErr: true},
		{name: "empty", token: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Provider{&libdnsnetsite.Provider{APIToken: tt.token}}
			err := p.Provision(caddy.Context{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if p.Provider.APIToken != tt.want {
				t.Errorf("token = %q, want %q", p.Provider.APIToken, tt.want)
			}
		})
	}
}

// TestDeleteRecordsRetries runs against a small imitation of the API that
// refuses the first writes because the zone changed.
func TestDeleteRecordsRetries(t *testing.T) {
	tests := []struct {
		name        string
		code        string // error code of the refused writes
		refusals    int    // how many writes are refused
		wantWrites  int
		wantDeleted int
	}{
		{"no conflict", "DNS_ZONE_CHANGED", 0, 1, 1},
		{"succeeds on the last attempt", "DNS_ZONE_CHANGED", maxDeleteAttempts - 1, maxDeleteAttempts, 1},
		{"gives up", "DNS_ZONE_CHANGED", maxDeleteAttempts, maxDeleteAttempts, 0},
		{"other errors are not retried", "ACCESS_DENIED", 1, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writes := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					fmt.Fprint(w, `{"success":true,"data":{"serial":1,"records":[
						{"id":"db:1","host":"_acme-challenge","type":"TXT","value":"abc","ttl_seconds":60}]}}`)
					return
				}
				writes++
				if writes <= tt.refusals {
					w.WriteHeader(http.StatusConflict)
					fmt.Fprintf(w, `{"success":false,"error":{"code":%q,"message":"refused"}}`, tt.code)
					return
				}
				fmt.Fprint(w, `{"success":true,"data":{"outcomes":[{"outcome":"applied"}]}}`)
			}))
			defer srv.Close()

			p := &Provider{&libdnsnetsite.Provider{APIToken: "abc", BaseURL: srv.URL}}
			deleted, err := p.DeleteRecords(context.Background(), "example.dk.", []libdns.Record{
				libdns.TXT{Name: "_acme-challenge", Text: "abc"},
			})

			if writes != tt.wantWrites {
				t.Errorf("writes = %d, want %d", writes, tt.wantWrites)
			}
			if len(deleted) != tt.wantDeleted {
				t.Errorf("deleted %d records, want %d", len(deleted), tt.wantDeleted)
			}
			if tt.wantDeleted > 0 {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			var apiErr *libdnsnetsite.Error
			if !errors.As(err, &apiErr) || apiErr.Code != tt.code {
				t.Errorf("error = %v, want code %s", err, tt.code)
			}
		})
	}
}

// TestModuleLoadsFromJSON checks that Caddy finds the module by its id, and
// that the JSON config reaches the embedded libdns provider.
func TestModuleLoadsFromJSON(t *testing.T) {
	info, err := caddy.GetModule("dns.providers.netsite")
	if err != nil {
		t.Fatalf("GetModule: %v", err)
	}
	p, ok := info.New().(*Provider)
	if !ok {
		t.Fatalf("New returned %T, want *Provider", info.New())
	}
	if err := json.Unmarshal([]byte(`{"api_token": "abc"}`), p); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if p.Provider.APIToken != "abc" {
		t.Errorf("token = %q, want %q", p.Provider.APIToken, "abc")
	}
}
