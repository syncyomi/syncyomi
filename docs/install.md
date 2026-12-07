# Installing

The quickest way is Docker, shown in the [README](../README.md#quick-start). This page covers the other ways to run SyncYomi and the settings people most often need.

## Docker

```yml
services:
  syncyomi:
    container_name: syncyomi
    image: ghcr.io/syncyomi/syncyomi:latest
    restart: unless-stopped
    environment:
      - TZ=${TZ}
    volumes:
      - ./config:/config
    ports:
      - 8282:8282
```

- Everything SyncYomi stores lives in `/config`: `config.toml` and, with SQLite, the database.
- Change the host port if `8282` is taken.
- With podman you may need `host = "0.0.0.0"` in `config.toml`.

## Binary

Download the build for your system from [releases](https://github.com/SyncYomi/SyncYomi/releases/latest) and run it:

```bash
syncyomi --config ~/.config/syncyomi/
```

The first start creates `config.toml` in that directory. To build from source, see [development](development.md).

### systemd

Create `/etc/systemd/system/syncyomi@.service`:

```ini
[Unit]
Description=SyncYomi service for %i
After=syslog.target network-online.target

[Service]
Type=simple
User=%i
Group=%i
ExecStart=/usr/bin/syncyomi --config=/home/%i/.config/syncyomi/

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable --now syncyomi@$USER
```

## Reaching the server from your devices

By default SyncYomi listens on `localhost` only, which suits a reverse proxy on the same machine.

- **Without a reverse proxy**, set `host = "0.0.0.0"` in `config.toml`, restart, and use `http://<the machine's IP>:8282` as the host in the app. On Linux, `ip -4 addr` shows the address.
- **Behind a reverse proxy** (Caddy, nginx, Traefik), proxy to `127.0.0.1:8282`. Served from a sub-directory, set `baseUrl` to it and strip the prefix in the proxy:

  ```nginx
  location /syncyomi/ {
      proxy_pass              http://127.0.0.1:8282;
      proxy_http_version      1.1;
      proxy_set_header        X-Forwarded-Host        $http_host;

      rewrite ^/syncyomi/(.*) /$1 break;
  }
  ```

- **Behind SSO or an access portal**, see [access-proxy.md](access-proxy.md) so sync keeps working.

## After installing

- **PostgreSQL** instead of SQLite, and every other setting: [operations.md](operations.md#configuration).
- **Passkeys**: set `webauthnOrigin` in `config.toml` to the https address you open SyncYomi at.
- **Locked out**: `syncyomi reset-password --config <config dir>`, described in [operations.md](operations.md#web-ui-password-and-login-protection).
