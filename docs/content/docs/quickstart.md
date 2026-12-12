---
title: "Quickstart"
weight: 20
---

# Quickstart

## 1. Install Cairn

```sh
curl -sSL https://raw.githubusercontent.com/ndy40/cairn/main/install.sh | sh
```

## 2. Launch the TUI

Run `cairn` with no arguments to open the interactive terminal UI:

```sh
cairn
```

### TUI Keybindings

| Key | Action |
|-----|--------|
| `↑` / `↓` or `j` / `k` | Navigate the bookmark list |
| `Enter` | Open selected bookmark in browser |
| `/` | Focus search bar |
| `Ctrl+P` | Add a bookmark from the clipboard |
| `e` | Edit tags on selected bookmark |
| `d` or `Delete` | Delete selected bookmark |
| `p` | Toggle pin on selected bookmark |
| `t` | Open the tag filter overlay |
| `a` | Open the archive view |
| `F1` or `?` | Toggle the help screen |
| `q` or `Ctrl+C` | Quit |

## 3. Add a Bookmark (non-interactive)

```sh
cairn add https://go.dev
```

Add with tags (up to 3):

```sh
cairn add https://pkg.go.dev --tags "go,reference,docs"
```

Cairn automatically fetches the page title and description.

## 4. Search

```sh
cairn search golang
```

Combine with JSON output for scripting:

```sh
cairn search "rust" --json | jq '.[].url'
```

## 5. List All Bookmarks

```sh
cairn list

# Newest first (default)
cairn list --order desc

# Oldest first
cairn list --order asc

# As JSON
cairn list --json
```

## 6. Delete a Bookmark

```sh
# Find the ID first
cairn list

# Then delete by ID
cairn delete 42
```

## 7. Pin a Bookmark

Pinned bookmarks are marked as permanent and won't be auto-archived.

```sh
cairn pin 42   # toggles pin on/off
```

## 8. Review and Restore Archived Bookmarks

Cairn can keep your active list tidy by **auto-archiving** stale bookmarks.
It is off by default; turn it on by setting `auto_archive_days` (see
[Auto-Archiving]({{< relref "/docs/configuration" >}}#auto-archiving)). When it
is on, each TUI startup moves any bookmark that isn't pinned to the archive once
it is at least `auto_archive_days` old **and** has been on this device for that
long. Archiving hides a bookmark from the main list so you can review or bring
it back later.

The second condition matters with sync: a bookmark that arrives from another
device keeps its original "added" date, which may be long ago, but it still
gets the full period in your active list on this device before it can be
archived.

Bookmarks don't stay in the archive forever: once one has been archived for
`archive_delete_days` (365 by default) it is deleted. Set `archive_delete_days`
to `0` to keep archived bookmarks indefinitely.

To browse the archive, launch the TUI and press `a`:

```sh
cairn
```

| Key | Action |
|-----|--------|
| `a` | Open the archive view (from the main list) |
| `↑` / `↓` or `j` / `k` | Navigate archived bookmarks |
| `r` | Restore the selected bookmark to the main list |
| `Esc` | Return to the main list |

Each archived entry shows its domain and the date it was archived. Pressing `r`
restores the selected bookmark: it clears the archive flag and date, moves the
bookmark back into your active list, and removes it from the archive view. The
restored bookmark appears in the main list immediately when you press `Esc`.
It is still old, though, so the next startup archives it again — pin it to keep
it in your list.

To keep a bookmark from being auto-archived in the first place, pin it (see the
previous step) — pinned bookmarks are treated as permanent and are never
archived. To turn auto-archiving off again, remove `auto_archive_days` or set
it to `0`; see [Auto-Archiving]({{< relref "/docs/configuration" >}}#auto-archiving).

## 9. Check Configuration

```sh
cairn config
```

Prints the resolved database path and whether the Dropbox app key is set.

## 10. Update Cairn

Check whether a newer version is available:

```sh
cairn update --check
```

Apply the update (downloads, verifies checksum, and replaces the binary atomically):

```sh
cairn update
```

Update the Vicinae browser extension (if installed):

```sh
cairn update --extension
```

## 11. Uninstall Cairn

Remove cairn, the Vicinae extension and the desktop app, and keep your bookmarks:

```sh
cairn uninstall
```

cairn lists the bookmark and config files it kept, with an `rm` command to delete them later. To delete them in the same step, add `--purge`. See [Installation → Uninstall]({{< relref "/docs/installation" >}}#uninstall) for details.

## Next Steps

- [Configuration]({{< relref "/docs/configuration" >}}) — set a custom DB path or Dropbox key
- [Dropbox Sync]({{< relref "/docs/sync" >}}) — sync bookmarks across devices
- [Vicinae Extension]({{< relref "/docs/browser-extension" >}}) — save bookmarks from the browser
- [Desktop App]({{< relref "/docs/desktop-app" >}}) — search and open bookmarks in an app window you can bring forward from anywhere with a global shortcut
