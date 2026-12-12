---
title: "Configuration"
weight: 40
---

# Configuration

Cairn can be configured via an optional JSON config file, environment variables, and CLI flags.

## Precedence (highest to lowest)

1. **Environment variables** — always win
2. **CLI flags** (e.g. `--db`)
3. **Config file** (`cairn.json`)
4. **Defaults** (OS-appropriate paths)

## Config File

Create a `cairn.json` file in your OS config directory:

| OS | Path |
|----|------|
| Linux | `$XDG_CONFIG_HOME/cairn/cairn.json` (default: `~/.config/cairn/cairn.json`) |
| macOS | `~/Library/Application Support/cairn/cairn.json` |
| Windows | `%APPDATA%\cairn\cairn.json` |

All keys are optional. Example:

```json
{
  "db_path": "/path/to/bookmarks.db",
  "dropbox_app_key": "your-app-key",
  "auto_archive_days": 180,
  "archive_delete_days": 365,
  "desktop_hotkey": "CmdOrCtrl+Shift+Space"
}
```

## Supported Settings

| JSON key | Environment variable | CLI flag | Description |
|----------|---------------------|----------|-------------|
| `db_path` | `CAIRN_DB_PATH` | `--db` | Path to the SQLite bookmark database |
| `dropbox_app_key` | `CAIRN_DROPBOX_APP_KEY` | — | Dropbox app key for sync |
| `auto_archive_days` | `CAIRN_AUTO_ARCHIVE_DAYS` | — | Archive bookmarks this many days old when the TUI starts. `0` (the default) turns [auto-archiving](#auto-archiving) off |
| `archive_delete_days` | `CAIRN_ARCHIVE_DELETE_DAYS` | — | Delete bookmarks that have been in the archive this many days (default `365`). `0` keeps them forever. Only applies when `auto_archive_days` is set |
| `desktop_hotkey` | `CAIRN_DESKTOP_HOTKEY` | — | [Desktop app]({{< relref "/docs/desktop-app" >}}#global-shortcut) global shortcut that brings the window forward (default `CmdOrCtrl+Shift+Space`; `off` disables it) |

## Auto-Archiving

{{< hint info >}}
**Auto-archiving is off by default.** Cairn never archives or deletes a
bookmark on its own unless you set `auto_archive_days`.
{{< /hint >}}

Auto-archiving keeps your active list tidy. When it is on, every time the TUI
starts Cairn does two things in the background:

1. **Archives stale bookmarks.** A bookmark is moved to the archive when it
   isn't pinned, is at least `auto_archive_days` old, and has been on this
   device for at least that long. Bookmarks that arrive through sync get the
   full period locally, whatever their original date.
2. **Deletes expired archived bookmarks.** A bookmark that has been in the
   archive for at least `archive_delete_days` is deleted permanently. Set
   `archive_delete_days` to `0` to keep archived bookmarks forever.

The TUI opens straight away while this runs; when it finishes the footer shows
how many bookmarks were archived and deleted. The CLI and the desktop app never
archive or delete anything — the sweep only runs when the TUI starts.

| Setting | Default | `0` means |
|---------|---------|-----------|
| `auto_archive_days` | `0` | Auto-archiving off — nothing is archived **or deleted** |
| `archive_delete_days` | `365` | Archived bookmarks are never deleted |

{{< hint warning >}}
**Deletions sync.** A bookmark deleted from the archive is deleted like any
other: if you use [sync]({{< relref "/docs/sync" >}}), it is removed from your
other devices too, even where auto-archiving is off.
{{< /hint >}}

You can review archived bookmarks and [restore]({{< relref "/docs/quickstart" >}}#8-review-and-restore-archived-bookmarks)
them from the archive view (press `a` in the TUI). A restored bookmark counts as
new again: it gets the full `auto_archive_days` in your list before it can be
archived again, and its original "added" date is kept. To protect a bookmark
permanently, pin it (`p` in the TUI, or `cairn pin <id>`) — pinned bookmarks are
never archived.

**Archive after six months, delete a year later** — add to `cairn.json`:

```json
{
  "auto_archive_days": 180,
  "archive_delete_days": 365
}
```

**Archive after six months, never delete:**

```json
{
  "auto_archive_days": 180,
  "archive_delete_days": 0
}
```

**Via environment variables:**

```sh
export CAIRN_AUTO_ARCHIVE_DAYS=180
export CAIRN_ARCHIVE_DELETE_DAYS=365
```

Values must be whole numbers of days, `0` or more. Anything else is replaced by
the default and Cairn prints a warning. Turning auto-archiving off leaves
bookmarks already in the archive where they are; you can still restore them.

Verify your settings with `cairn config` (see below); it prints
`CAIRN_AUTO_ARCHIVE_DAYS` and `CAIRN_ARCHIVE_DELETE_DAYS`.

{{< hint info >}}
**Upgrading from an earlier version?** `disable_auto_archive` has been
removed. Archiving is now off unless `auto_archive_days` is set, so you can
delete the old key; it is ignored if left in place. Earlier versions archived
bookmarks after 30 days — set `"auto_archive_days": 30` to keep that.
{{< /hint >}}

## Inspect Resolved Config

```sh
cairn config
```

Prints the effective values that Cairn will use, after applying all precedence rules.

## Database Location

If `db_path` is not set, Cairn uses a platform-appropriate default:

| OS | Default path |
|----|-------------|
| Linux | `$XDG_DATA_HOME/cairn/bookmarks.db` (default: `~/.local/share/cairn/bookmarks.db`) |
| macOS | `~/Library/Application Support/cairn/bookmarks.db` |
| Windows | `%APPDATA%\cairn\bookmarks.db` |

The database is created automatically on first run if it does not exist.

## Security Notes

- Store `dropbox_app_key` in `cairn.json`, not in environment variables — env vars are visible in process listings (`ps aux`) and shell history
- Ensure `cairn.json` has owner-only read permissions: `chmod 600 ~/.config/cairn/cairn.json`
- Never commit `cairn.json` or `sync.json` to version control

See [Security]({{< relref "/docs/security" >}}) for full guidance.
