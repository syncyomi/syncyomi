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
| Web UI | everything except the sync API | a browser | password or passkey, session cookie |
| Sync API | `/api/sync/*` | the apps | the `X-API-Token` header |

With a `baseUrl` such as `/syncyomi/`, the sync API is under `/syncyomi/api/sync/*`.

## The setup that works with every client

Put the proxy's login in front of the web UI and let `/api/sync/*` through without it.

This does not leave the sync API open. Every request under `/api/sync/` still needs a valid API
key or a web UI session, and SyncYomi answers `401` without one. API keys are 128 random bits, so
they cannot be guessed; treat one like a password and delete it under *Settings → API Keys* if a
device is lost.

Health checks (`/api/healthz/liveness` and `/api/healthz/readiness`) take no credentials. Let
them through as well if a monitor outside the proxy calls them.

### Cloudflare Access

Create two self-hosted applications for the same hostname. Cloudflare applies the one with the
most specific path.

1. `sync.example.com` with your normal *Allow* policy (your identity provider, your email).
2. `sync.example.com/api/sync` with a single policy whose action is *Bypass* and whose rule
   includes *Everyone*.

### Authelia

Rules are matched top to bottom, so the bypass comes first.

```yaml
access_control:
  rules:
    - domain: sync.example.com
      resources:
        - '^/api/sync/.*$'
      policy: bypass
    - domain: sync.example.com
      policy: one_factor
```

### Authentik

In the proxy provider for SyncYomi, add the sync API to *Unauthenticated Paths* (one regular
expression per line):

```
^/api/sync/.*
```

### nginx with `auth_request` or basic auth

Protect `/` and declare the sync API as its own location without the auth directives.

```nginx
location / {
    auth_request /auth;            # or auth_basic "SyncYomi";
    proxy_pass http://127.0.0.1:8282;
}

location /api/sync/ {
    auth_request off;              # or auth_basic off;
    proxy_pass http://127.0.0.1:8282;
    client_max_body_size 0;
    proxy_request_buffering off;
    proxy_read_timeout 300s;
}
```

A sync upload can be large and a merge can take a while on a big library, which is what the last
three lines are for. Cloudflare limits a request body to 100 MB on the free plan; clients that
split a full sync into parts stay well under it.

## Keeping the proxy's login on the sync API too

This needs a client that can send the proxy's credentials with each sync request, for example a
Cloudflare Access service token (`CF-Access-Client-Id` and `CF-Access-Client-Secret` headers) or
a basic-auth `Authorization` header. Whether a client can do that is up to the client; check its
sync settings for extra request headers. A browser login (an SSO redirect) cannot be completed by
a sync client at all.

If you go this way, the `X-API-Token` header must still reach SyncYomi unchanged, and the proxy
must answer a rejected request with an error status, not a redirect to a login page.

## Forward the client address

SyncYomi limits failed web UI logins per client address, and it reads that address from
`X-Real-IP` or `X-Forwarded-For`. Make the proxy set one of them from the connection it accepted,
overwriting whatever the client sent:

```nginx
proxy_set_header X-Real-IP $remote_addr;
```

Without it, every visitor appears to come from the proxy, so one person's failed logins block
everybody for 15 minutes. See
[Web UI password and login protection](operations.md#web-ui-password-and-login-protection).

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
