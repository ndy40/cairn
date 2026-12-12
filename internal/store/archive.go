package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ArchivePolicy controls the automatic archive lifecycle.
type ArchivePolicy struct {
	// ArchiveAfterDays is how old a bookmark must be before it is archived.
	// Zero (or less) turns the whole lifecycle off: nothing is archived or
	// deleted automatically.
	ArchiveAfterDays int
	// DeleteAfterDays is how long a bookmark stays in the archive before it is
	// deleted. Zero (or less) means archived bookmarks are never deleted.
	DeleteAfterDays int
}

// ApplyArchivePolicy archives stale bookmarks and then deletes bookmarks that
// have been archived for longer than the policy allows. It does nothing when
// ArchiveAfterDays is not set. Returns the number archived and deleted.
func (s *Store) ApplyArchivePolicy(p ArchivePolicy) (archived, deleted int, err error) {
	if p.ArchiveAfterDays <= 0 {
		return 0, 0, nil
	}
	archived, err = s.ArchiveStale(p.ArchiveAfterDays)
	if err != nil {
		return 0, 0, err
	}
	if p.DeleteAfterDays > 0 {
		deleted, err = s.PurgeArchived(p.DeleteAfterDays)
		if err != nil {
			return archived, 0, err
		}
	}
	return archived, deleted, nil
}

// ArchiveStale moves eligible stale bookmarks to the archive.
// A bookmark is eligible if it is not permanent AND not already archived AND
// created_at is at least days ago AND it has been on this device (first_seen_at)
// for at least days. Rows without first_seen_at fall back to created_at.
// Returns the number of bookmarks archived.
func (s *Store) ArchiveStale(days int) (int, error) {
	if days <= 0 {
		return 0, fmt.Errorf("archive stale: days must be positive, got %d", days)
	}
	cutoff := fmt.Sprintf("-%d days", days)
	res, err := s.db.Exec(`
		UPDATE bookmarks
		SET    is_archived = 1,
		       archived_at = datetime('now')
		WHERE  is_permanent = 0
		  AND  is_archived  = 0
		  AND  julianday(created_at) <= julianday('now', ?)
		  AND  julianday(COALESCE(first_seen_at, created_at)) <= julianday('now', ?)
	`, cutoff, cutoff)
	if err != nil {
		return 0, fmt.Errorf("archive stale: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

// PurgeArchived permanently deletes bookmarks that have been in the archive
// for at least days. Each deletion is recorded as a pending sync change, like
// DeleteByID, so the bookmarks are not pulled back from other devices.
// Returns the number of bookmarks deleted.
func (s *Store) PurgeArchived(days int) (int, error) {
	if days <= 0 {
		return 0, fmt.Errorf("purge archived: days must be positive, got %d", days)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`
		SELECT id, uuid, url FROM bookmarks
		WHERE  is_archived = 1
		  AND  archived_at IS NOT NULL
		  AND  julianday(archived_at) <= julianday('now', ?)
	`, fmt.Sprintf("-%d days", days))
	if err != nil {
		return 0, fmt.Errorf("find expired archived bookmarks: %w", err)
	}
	type expired struct {
		id   int64
		uuid string
		url  string
	}
	var victims []expired
	for rows.Next() {
		var e expired
		if err := rows.Scan(&e.id, &e.uuid, &e.url); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan expired archived bookmark: %w", err)
		}
		victims = append(victims, e)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, v := range victims {
		payload, err := json.Marshal(DeletePayload{URL: v.url})
		if err != nil {
			return 0, fmt.Errorf("encode delete payload: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM bookmarks WHERE id = ?`, v.id); err != nil {
			return 0, fmt.Errorf("delete archived bookmark: %w", err)
		}
		if err := s.InsertPendingChange(tx, v.uuid, "delete", string(payload)); err != nil {
			return 0, fmt.Errorf("record pending change: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit purge: %w", err)
	}
	return len(victims), nil
}

// ListArchived returns all archived bookmarks ordered by archived_at descending.
func (s *Store) ListArchived() ([]*Bookmark, error) {
	rows, err := s.db.Query(
		`SELECT id, uuid, url, domain, title, description, created_at, updated_at, tags, last_visited_at, is_permanent, is_archived, archived_at
		 FROM bookmarks WHERE is_archived = 1 ORDER BY archived_at DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list archived: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanBookmarks(rows)
}

// RestoreByID moves an archived bookmark back to the active list. It also
// resets first_seen_at to now, so the restored bookmark gets the full
// auto-archive period again instead of being re-archived on the next sweep.
// first_seen_at is local-only, so this does not alter the synced added date.
func (s *Store) RestoreByID(id int64) error {
	_, err := s.db.Exec(
		`UPDATE bookmarks SET is_archived = 0, archived_at = NULL, first_seen_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return fmt.Errorf("restore bookmark: %w", err)
	}
	return nil
}

// SetPermanent sets or clears the permanent flag on a bookmark. It counts as an
// edit: updated_at is bumped and a pending sync change is recorded, so the pin
// reaches other devices. Returns ErrNotFound if the ID does not exist.
func (s *Store) SetPermanent(id int64, permanent bool) error {
	var bookmarkUUID string
	err := s.db.QueryRow(`SELECT uuid FROM bookmarks WHERE id = ?`, id).Scan(&bookmarkUUID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lookup bookmark uuid: %w", err)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(
		`UPDATE bookmarks SET is_permanent = ?, updated_at = ? WHERE id = ?`, boolToInt(permanent), now, id,
	); err != nil {
		return fmt.Errorf("set permanent: %w", err)
	}

	if _, err := tx.Exec(
		`INSERT INTO pending_sync(bookmark_uuid, operation, payload, created_at) VALUES (?, 'update', '{}', ?)`,
		bookmarkUUID, now,
	); err != nil {
		return fmt.Errorf("record pending change: %w", err)
	}

	return tx.Commit()
}
