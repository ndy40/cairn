# Cairn

A CLI bookmark manager with a terminal UI and a [Vicinae](https://vicinae.com) browser extension.

Cairn stores bookmarks locally in SQLite, supports full-text search, tags, pinning, archiving, and optional Dropbox sync across machines.

## Features

- Interactive TUI for browsing and managing bookmarks
- Add, search, list, and delete bookmarks from the command line
- Full-text search (SQLite FTS5)
- Tags, pinning, and archiving
- Dropbox sync with automatic push/pull
- JSON output mode for scripting
- Vicinae browser extension for searching and saving bookmarks
- Desktop app (Linux and macOS): a native app window with a global shortcut to search, add and open bookmarks

## Documentation

Project documentation is available at https://ndy40.github.io/cairn/.

## Installation

### Quick install (Linux / macOS)

```sh
curl -sSL https://raw.githubusercontent.com/ndy40/cairn/main/install.sh | sh
```

This downloads the latest release binary for your platform and places it in `/usr/local/bin`. Since `/usr/local/bin` is typically in your system PATH, `cairn` should be accessible immediately.

**Note:** The installer may prompt for `sudo` to write to `/usr/local/bin`. If you prefer not to use `sudo` or want to install elsewhere, use:

```sh
sh install.sh --install-dir ~/.local/bin
```

Then add `~/.local/bin` to your PATH:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

### Install options

```sh
# Install to a custom directory
sh install.sh --install-dir /usr/local/bin

# Install a specific version
sh install.sh --version v0.0.1

# Non-interactive (CI/CD)
sh install.sh -y

# Non-interactive with Vicinae extension
sh install.sh -y --with-extension

# Non-interactive with Vicinae extension (curl installer)
curl -sSL https://raw.githubusercontent.com/ndy40/cairn/main/install.sh | sh -s -- -y --with-extension

# Also install the desktop app
curl -sSL https://raw.githubusercontent.com/ndy40/cairn/main/install.sh | sh -s -- -y --with-desktop
```

`--with-desktop` installs `cairn-desktop` and, on Linux, an app menu entry. The
installer no longer sets the desktop app to start at login; turn that on in
Cairn's Settings. `--no-autostart` is still accepted but does nothing, and login
items created by earlier installs keep working.

If Vicinae is installed on your system, the installer will offer to set up the Cairn extension automatically.

### Build from source

Requires Go 1.22+.

```sh
git clone https://github.com/ndy40/cairn.git
cd cairn
go build -o cairn ./cmd/cairn/
```

## Usage

Launch the interactive TUI:

```sh
cairn
```

### Commands

```
cairn                                        Launch interactive TUI
cairn add <url> [--tags <tags>]              Save a bookmark non-interactively
cairn list [--json] [--order asc|desc]       List all bookmarks
cairn search <query> [--json] [--limit N]    Search bookmarks
cairn delete <id>                            Delete a bookmark by ID
cairn pin <id>                               Toggle pin flag on a bookmark
cairn sync <command>                         Manage bookmark sync
cairn update [--check] [--extension|--desktop] Update cairn to the latest release
cairn uninstall [--purge] [-y]               Remove cairn (keeps bookmarks unless --purge)
cairn version                                Print version
cairn help                                   Show help
```

### Sync

Cairn can sync bookmarks to Dropbox. Set the `CAIRN_DROPBOX_APP_KEY` environment variable and run:

```sh
cairn sync setup
```

| Sync command         | Description                          |
|----------------------|--------------------------------------|
| `cairn sync setup`   | Connect to Dropbox and set up sync   |
| `cairn sync push`    | Push local changes to cloud          |
| `cairn sync pull`    | Pull remote changes from cloud       |
| `cairn sync status`  | Show sync status                     |
| `cairn sync auth`    | Re-authenticate with Dropbox         |
| `cairn sync unlink`  | Disconnect sync (keeps local data)   |

### Update

```sh
cairn update                      # Download and apply the latest cairn release (and desktop app, if installed)
cairn update --check              # Check for a newer version without applying it
cairn update --extension          # Download and apply the latest Vicinae extension
cairn update --extension --check  # Check extension version without applying
cairn update --desktop            # Download and apply the latest desktop app only
```

### Uninstall

```sh
cairn uninstall          # Remove cairn, the Vicinae extension and desktop app; keep your bookmarks
cairn uninstall --purge  # Also delete the database, cairn.json and sync.json
```

Without `--purge`, cairn lists the files it kept and prints an `rm` command to delete them later. The copy of your bookmarks in Dropbox is never deleted.

#### Enable Dropbox integration

1. Create or obtain a Dropbox app key.
2. Provide the app key to Cairn:
   - Preferred: add `"dropbox_app_key"` to your `cairn.json`
   - Alternative (quick test): export `CAIRN_DROPBOX_APP_KEY`
3. Run `cairn sync setup` to authenticate, then use `cairn sync push|pull|status`.

## Configuration

Cairn can be configured via an optional JSON config file, environment variables, and CLI flags.

### Precedence (highest to lowest)

1. **Environment variables** — always win
2. **CLI flags** (e.g., `--db`)
3. **Config file** (`cairn.json`)
4. **Defaults** (OS-appropriate paths)

### Config file

Create a `cairn.json` file in your OS config directory:

| OS      | Path                                                      |
|---------|-----------------------------------------------------------|
| Linux   | `$XDG_CONFIG_HOME/cairn/cairn.json` (default: `~/.config/cairn/cairn.json`) |
| macOS   | `~/Library/Application Support/cairn/cairn.json`          |
| Windows | `%APPDATA%/cairn/cairn.json`                              |

All keys are optional. Example:

```json
{
  "db_path": "/path/to/bookmarks.db",
  "dropbox_app_key": "your-app-key"
}
```

### Supported settings

| JSON key          | Environment variable      | CLI flag | Description                          |
|-------------------|---------------------------|----------|--------------------------------------|
| `db_path`         | `CAIRN_DB_PATH`           | `--db`   | Path to the SQLite bookmark database |
| `dropbox_app_key` | `CAIRN_DROPBOX_APP_KEY`   | —        | Dropbox app key for sync             |
| `auto_archive_days` | `CAIRN_AUTO_ARCHIVE_DAYS` | — | Archive bookmarks this many days old on TUI startup; `0` (default) turns auto-archiving off |
| `archive_delete_days` | `CAIRN_ARCHIVE_DELETE_DAYS` | — | Delete bookmarks archived this many days ago (default `365`); `0` keeps them forever |
| `desktop_hotkey`  | `CAIRN_DESKTOP_HOTKEY`    | —        | Global shortcut for the desktop app window (default `CmdOrCtrl+Shift+Space`; `off` disables it) |

Run `cairn config` to see the resolved configuration values.

## Security

### Credentials Storage

**Dropbox App Key** (`dropbox_app_key`):
- Store in `cairn.json` (config directory), NOT as an environment variable
- **Do not** use `CAIRN_DROPBOX_APP_KEY` environment variable in production — it's visible in process listings (`ps aux`), logs, and CI/CD output
- The app key is a shared secret for the entire application; keep it secure

**OAuth2 Tokens** (`sync.json`):
- Sync credentials are stored in `~/.config/cairn/sync.json` (Linux), `~/Library/Application Support/cairn/sync.json` (macOS), or `%APPDATA%/cairn/sync.json` (Windows)
- **Tokens are stored in plaintext** — ensure the config directory is protected with restrictive file permissions (owner-only)
- File is created with `0600` permissions (owner-only) automatically
- **If `sync.json` is compromised, anyone with access can:**
  - Read and write your Dropbox bookmarks
  - Potentially access other files in your Dropbox account through the app's granted permissions
  - Impersonate your Dropbox session

### Best Practices

1. **Restrict config file access** — Never share or commit `cairn.json` or `sync.json` to version control
2. **Don't use env vars for secrets in production** — Environment variables are visible in process listings and logs
3. **Protect your machine** — Since tokens are stored in plaintext, ensure your system is secured with disk encryption and strong authentication
4. **Unlink sync if you lose access** — Run `cairn sync unlink` to revoke access; local bookmarks are preserved

For responsible security disclosure, see [SECURITY.md](SECURITY.md).

## Vicinae Extension

The `vicinae-extension/` directory contains a Vicinae extension that provides:

- Search bookmarks from the launcher
- Browse and list all bookmarks
- Save the current page as a bookmark

See [vicinae-extension/README.md](vicinae-extension/README.md) for details.

## Desktop App

The `desktop/` directory contains `cairn-desktop`, a [Wails v3](https://v3.wails.io)
app for Linux and macOS. It opens as a normal app window from the app menu on
Linux or the Applications folder on macOS, and you can bring it forward from
anywhere with the global shortcut
`Ctrl+Shift+Space` (`Cmd+Shift+Space` on macOS) or `cairn-desktop --toggle`.
In the window you can:

- Search bookmarks with the same ranking as the TUI, and open one with `Enter`
- Add a bookmark (`Ctrl+N`), with the URL pre-filled from the clipboard
- Sync automatically with Dropbox, if sync is set up

It shares the CLI's database and config. See the
[Desktop App guide](https://ndy40.github.io/cairn/docs/desktop-app/) for
installation, hotkey setup on GNOME/Wayland, and building from source.

## License

MIT

