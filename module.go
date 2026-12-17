// Package netsite is a Caddy module that manages DNS records at Netsite
// (https://www.netsite.dk), mainly to solve ACME DNS-01 challenges.
package netsite

import (
	"context"
	"errors"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/libdns/libdns"
	libdnsnetsite "github.com/libdns/netsite"
)

// maxDeleteAttempts is how often DeleteRecords tries when the zone keeps
// changing between its read and its write.
const maxDeleteAttempts = 3

// Provider lets Caddy read and manipulate DNS records hosted by Netsite. It
// embeds the libdns provider, so it has the same JSON fields and methods.
type Provider struct{ *libdnsnetsite.Provider }

func init() {
	caddy.RegisterModule(Provider{})
}

// CaddyModule returns the Caddy module information.
func (Provider) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "dns.providers.netsite",
		New: func() caddy.Module { return &Provider{new(libdnsnetsite.Provider)} },
	}
}

// Provision resolves placeholders such as {env.NETSITE_API_TOKEN} in the API
// token. Implements caddy.Provisioner.
func (p *Provider) Provision(ctx caddy.Context) error {
	p.Provider.APIToken = caddy.NewReplacer().ReplaceAll(p.Provider.APIToken, "")
	if p.Provider.APIToken == "" {
		return errors.New("netsite: API token is empty; if it is a placeholder, check that it has a value")
	}
	return nil
}

// DeleteRecords deletes records, and tries again if someone else changed the
// zone at the same time. Caddy cleans up a challenge record only once, so
// without this a conflict would leave the record in the zone.
func (p *Provider) DeleteRecords(ctx context.Context, zone string, records []libdns.Record) ([]libdns.Record, error) {
	for attempt := 1; ; attempt++ {
		deleted, err := p.Provider.DeleteRecords(ctx, zone, records)
		if attempt < maxDeleteAttempts && isZoneChanged(err) {
			continue // nothing was deleted
		}
		return deleted, err
	}
}

func isZoneChanged(err error) bool {
	var apiErr *libdnsnetsite.Error
	return errors.As(err, &apiErr) && apiErr.Code == "DNS_ZONE_CHANGED"
}

// UnmarshalCaddyfile sets up the DNS provider from Caddyfile tokens. Syntax:
//
//	netsite [<api_token>] {
//	    api_token <api_token>
//	}
//
// Placeholders in the token are resolved later, by Provision.
func (p *Provider) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	d.Next() // consume the provider name

	if d.NextArg() {
		p.Provider.APIToken = d.Val()
	}
	if d.NextArg() {
		return d.ArgErr()
	}
	for nesting := d.Nesting(); d.NextBlock(nesting); {
		switch d.Val() {
		case "api_token":
			if p.Provider.APIToken != "" {
				return d.Err("API token already set")
			}
			if !d.NextArg() {
				return d.ArgErr()
			}
			p.Provider.APIToken = d.Val()
			if d.NextArg() {
				return d.ArgErr()
			}
		default:
			return d.Errf("unrecognized subdirective '%s'", d.Val())
		}
	}
	if p.Provider.APIToken == "" {
		return d.Err("missing API token")
	}
	return nil
}

// Interface guards
var (
	_ caddyfile.Unmarshaler = (*Provider)(nil)
	_ caddy.Provisioner     = (*Provider)(nil)
	_ libdns.RecordAppender = (*Provider)(nil)
	_ libdns.RecordDeleter  = (*Provider)(nil)
)
