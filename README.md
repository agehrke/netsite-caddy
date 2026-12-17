Netsite module for Caddy
========================

This package contains a DNS provider module for [Caddy](https://github.com/caddyserver/caddy).
It can be used to manage DNS records with [Netsite](https://www.netsite.dk), and to get
certificates with the ACME DNS challenge.

Netsite's DNS API is in beta and may change without notice.

## Caddy module name

```
dns.providers.netsite
```

## API key

Create an API key at Netsite. The **Certificate renewal** permission is enough for the ACME DNS
challenge: it can only write TXT records at `_acme-challenge`.

## Config examples

With the Caddyfile, for all sites:

```
{
	acme_dns netsite {env.NETSITE_API_TOKEN}
}
```

or for one site:

```
*.example.dk {
	tls {
		dns netsite {env.NETSITE_API_TOKEN}
	}
}
```

With JSON, [configure the ACME issuer](https://caddyserver.com/docs/json/apps/tls/automation/policies/issuer/acme/):

```json
{
	"module": "acme",
	"challenges": {
		"dns": {
			"provider": {
				"name": "netsite",
				"api_token": "{env.NETSITE_API_TOKEN}"
			}
		}
	}
}
```

## Building

With [xcaddy](https://github.com/caddyserver/xcaddy), while `github.com/libdns/netsite` is not
published and is checked out next to this repository:

```sh
xcaddy build \
	--with github.com/caddy-dns/netsite=. \
	--with github.com/libdns/netsite=../netsite-libdns
```

Check that the module is included:

```sh
./caddy list-modules | grep netsite
```
