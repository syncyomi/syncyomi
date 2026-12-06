# Running SyncYomi behind SSO or an access proxy

Read this when SyncYomi is reachable from the internet and you want a login portal (Cloudflare
Access, Authelia, Authentik, basic auth) in front of it.

## What breaks, and why

An access proxy answers every request it does not recognise with its own login page. A browser
follows that page and signs in. A sync client cannot: TachiyomiSY, Komikku and Suwayomi-Server
send an API key and expect SyncYomi to answer, so a login page in the way makes every sync fail.

SyncYomi has two kinds of traffic, and they need different treatment:

| Traffic | Paths | Who sends it | How SyncYomi authenticates it |
|---|---|---|---|
| Sync API | `/api/sync/content`, `/api/sync/event`, `/api/sync/v2/*` | the apps | the `X-API-Token` header |
| Web UI | everything else, including `/api/sync/admin/*` | a browser | password or passkey, session cookie |

## The setup that works with every client

Put the proxy's login in front of the web UI and let only the three sync API paths through
without it.

This does not leave those paths open. Each still needs a valid API key or a web UI session, and
SyncYomi answers `401` without one. API keys are 128 random bits, so they cannot be guessed;
treat one like a password and delete it on the *API keys* page if a device is lost.

Do not bypass all of `/api/sync/`: `/api/sync/admin/*` is what the web UI uses to show devices
and to download or restore sync history, and it belongs behind the proxy with the rest of the UI.

Health checks (`/api/healthz/liveness` and `/api/healthz/readiness`) take no credentials. Let
them through as well if a monitor outside the proxy calls them.

The examples assume SyncYomi is served at the root of `sync.example.com`. With a `baseUrl` such
as `/syncyomi/`, put that prefix in front of every path below.

Password managers open `/.well-known/change-password` to find the page for changing a password, and
SyncYomi answers it with a redirect to the *Settings* page. Browsers ask for it at the root of the
host, not under the `baseUrl` prefix, so a proxy that serves SyncYomi under a prefix needs a rule
that sends that one path to SyncYomi as well.

### Cloudflare Access

Create two self-hosted applications for the same hostname. The more specific path wins.

1. `sync.example.com` with your normal *Allow* policy (your identity provider, your email).
2. An application with the three paths `sync.example.com/api/sync/v2`,
   `sync.example.com/api/sync/content` and `sync.example.com/api/sync/event`, and a single
   policy whose action is *Bypass* and whose rule includes *Everyone*.

### Authelia

Rules are matched top to bottom, so the bypass comes first.

```yaml
access_control:
  rules:
    - domain: sync.example.com
      resources:
        - '^/api/sync/(content|event|v2/)'
      policy: bypass
    - domain: sync.example.com
      policy: one_factor
```

### Authentik

In the proxy provider for SyncYomi, add the sync API to *Unauthenticated Paths* (one regular
expression per line). In *Proxy* and *Forward auth (single application)* mode the expression is
matched against the path:

```
^/api/sync/(content|event|v2/)
```

In *Forward auth (domain level)* mode it is matched against the whole address:

```
^https://sync\.example\.com/api/sync/(content|event|v2/)
```

### nginx with `auth_request` or basic auth

Put the auth directive on `/` only, and give the sync API its own location without it.

```nginx
location / {
    auth_request /auth;            # or auth_basic "SyncYomi";
    proxy_pass http://127.0.0.1:8282;
}

location ~ ^/api/sync/(content|event|v2/) {
    proxy_pass http://127.0.0.1:8282;
    proxy_http_version 1.1;
    proxy_request_buffering off;
    client_max_body_size 0;
    proxy_read_timeout 300s;
}
```

If the auth directive sits at `server` level instead, add `auth_request off;` (or
`auth_basic off;`) to the sync location. The last four lines are there because a sync upload can
be large and a merge can take a while on a big library. Cloudflare limits a request body to
100 MB on the Free and Pro plans; SyncYomi's own default limit (`syncMaxBodySizeMB`) is 64 MB.

## Keeping the proxy's login on the sync API too

This needs a client that can send the proxy's credentials with each sync request, for example a
Cloudflare Access service token (`CF-Access-Client-Id` and `CF-Access-Client-Secret` headers,
with a policy whose action is *Service Auth*) or a basic-auth `Authorization` header. Whether a
client can do that is up to the client; check its sync settings for extra request headers. A
browser login (an SSO redirect) cannot be completed by a sync client at all.

If you go this way, the `X-API-Token` header must still reach SyncYomi unchanged, and the proxy
must answer a rejected request with an error status, not a redirect to a login page.

## Forward the client address

SyncYomi limits failed web UI logins per client address. It takes the address from the first of
these headers that is present: `True-Client-IP`, `X-Real-IP`, then the leftmost entry of
`X-Forwarded-For`. It trusts whatever arrives, so the proxy has to set them itself. In nginx, put
these in every `location` that proxies to SyncYomi; a location with any `proxy_set_header` of its
own ignores the ones set at `server` level:

```nginx
proxy_set_header True-Client-IP  $remote_addr;
proxy_set_header X-Real-IP       $remote_addr;
proxy_set_header X-Forwarded-For $remote_addr;
```

When nginx itself sits behind Cloudflare, `$remote_addr` is a Cloudflare address. Restore the
visitor's address first with `real_ip_header CF-Connecting-IP;` and a `set_real_ip_from` line for
each Cloudflare range.

If the proxy passes a client-supplied header through, as a Cloudflare Tunnel pointed straight at
SyncYomi can, a visitor can choose the address the limit counts against and so evade it. The
proxy's own login in front of the web UI is what protects the password in that setup. See
[Web UI password and login protection](operations.md#web-ui-password-and-login-protection).

## CrowdSec AppSec on Traefik

With the [CrowdSec bouncer plugin](https://github.com/maxlerebourg/crowdsec-bouncer-traefik-plugin)
for Traefik and AppSec enabled (`crowdsecAppsecEnabled: true`), a sync can fail with `403` on
`/api/sync/v2/merge` while every other request works. Nothing shows in SyncYomi's log, because
the plugin answers before the request reaches it, and CrowdSec lists no decision for the address.

TachiyomiSY streams the merge upload, so over HTTP/2 or HTTP/3 it has no `Content-Length`. The
plugin cannot buffer such a body for AppSec, and its default
(`crowdsecAppsecUnreadableBodyBlock: true`) is to block the request. In the Traefik access log
the line has status `403`, no backend and a duration of `0ms`. A `curl` upload of a file does
send a `Content-Length`, so it passes and does not reproduce the problem.

Both fixes go in the plugin's middleware configuration. The first leaves AppSec out of the three
sync API paths, which only carry a compressed backup that its rules cannot read. IP bans from
CrowdSec still apply to them, unless the plugin runs in `crowdsecMode: appsec`, which has no ban
check:

```yaml
crowdsecAppsecExcludedLocations:
  - sync.example.com/api/sync/v2/
  - sync.example.com/api/sync/content
  - sync.example.com/api/sync/event
```

The second sends a request whose body the plugin cannot read to AppSec with its headers only, and
the body is not inspected. It applies to every route that uses the middleware, so give the
SyncYomi router a middleware of its own if you want it limited to SyncYomi:

```yaml
crowdsecAppsecUnreadableBodyBlock: false
```

## Checking it

From outside your network, with no proxy session:

```bash
curl -i https://sync.example.com/api/sync/v2/capabilities
```

`401 Unauthorized` from SyncYomi means the sync API is getting through and is asking for a key. A
redirect, an HTML page or the proxy's own error means the proxy is still in the way.

```bash
curl -i -H "X-API-Token: <your key>" https://sync.example.com/api/sync/v2/capabilities
```

That should answer `200` with a small JSON document. Then open `https://sync.example.com/` in a
private browser window: you should get the proxy's login, not the SyncYomi one.
