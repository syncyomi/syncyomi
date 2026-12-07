<h1 align="center">
  <img alt="SyncYomi logo" src=".github/images/logo.png" width="140"/><br/>
  SyncYomi
</h1>

<p align="center">Keep your manga library and reading progress in sync across every device. A small server you host yourself, for TachiyomiSY, Komikku and Suwayomi.</p>

<p align="center">
  <a href="https://github.com/SyncYomi/SyncYomi/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/SyncYomi/SyncYomi?style=for-the-badge"></a>
  <img alt="Downloads" src="https://img.shields.io/github/downloads/SyncYomi/SyncYomi/total?style=for-the-badge">
  <a href="https://discord.gg/aydqBWAZs8"><img alt="Discord" src="https://img.shields.io/discord/1099009852791083058?label=Discord&logo=discord&style=for-the-badge"></a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/images/screenshots/overview-dark.png">
  <img alt="The SyncYomi overview page: devices, libraries, API keys and recent activity" src=".github/images/screenshots/overview-light.png">
</picture>

## What you get

- **One library on every device.** The server merges what each device sends, so reading on your phone and your tablet no longer overwrites one or the other.
- **See what is happening.** Live progress while a device syncs, a history of what each sync changed, and a clear reason when one fails.
- **Know your devices.** Which ones are up to date, which are behind, and which still use an old app.
- **Safe by default.** Server-side backups of every library with rollback, sign-in with a password or a passkey, and API keys you can delete at any time.
- **Notifications** to Discord, Telegram, ntfy, Notifiarr or any webhook.
- **Easy to run.** One binary or one container, SQLite or PostgreSQL, on Linux, Windows, macOS and FreeBSD, x86 or ARM.
- **Yours to style.** Six themes, each in light and dark.

| | |
|---|---|
| <img alt="API keys with a device syncing live" src=".github/images/screenshots/keys-dark.png"> | <img alt="Sakura theme" src=".github/images/screenshots/theme-sakura.png"> |
| <img alt="Matcha theme in light mode" src=".github/images/screenshots/theme-matcha.png"> | <img alt="Dusk theme" src=".github/images/screenshots/theme-dusk.png"> |

## Quick start

Create a `docker-compose.yml`:

```yml
services:
  syncyomi:
    container_name: syncyomi
    image: ghcr.io/syncyomi/syncyomi:latest
    restart: unless-stopped
    volumes:
      - ./config:/config
    ports:
      - 8282:8282
```

```bash
docker compose up -d
```

Then:

1. Open `http://<your-server>:8282` and create your account.
2. The overview page walks you through creating an API key.
3. In the app, go to **More > Data and storage**, set **Sync** to **SyncYomi**, then scan the key's QR code or paste the host and key.

Use the same API key on every device that should share a library. A different key is a different library.

Prefer a plain binary, systemd, a reverse proxy or PostgreSQL? See [Installing](docs/install.md).

## Apps

| App | Get it |
|---|---|
| TachiyomiSY | [Releases](https://github.com/jobobby04/TachiyomiSY/releases/latest) |
| Komikku | [Releases](https://github.com/komikku-app/komikku/releases/latest) |
| Suwayomi-Server | [Releases](https://github.com/Suwayomi/Suwayomi-Server/releases/latest) |

Back up your library in the app before you turn sync on for the first time (**More > Data and storage > Create backup**).

## Documentation

| | |
|---|---|
| [Installing](docs/install.md) | binary, systemd, reverse proxy, direct IP access |
| [Operations](docs/operations.md) | configuration, databases, backups, notifications, upgrades |
| [Access proxy](docs/access-proxy.md) | SSO or Cloudflare Access in front of SyncYomi |
| [All documentation](docs/README.md) | architecture, API, sync protocol, development |

## Community

Questions and ideas are welcome on [Discord](https://discord.gg/aydqBWAZs8). Bugs go to [issues](https://github.com/SyncYomi/SyncYomi/issues).

SyncYomi is free software under the [GPL-2.0](LICENSE).
