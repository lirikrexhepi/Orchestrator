package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type WallpaperMeta struct {
	ID        string
	Label     string
	MimeType  string
	CreatedAt time.Time
}

type WallpaperRecord struct {
	WallpaperMeta
	Data []byte
}

type WallpaperRepo struct {
	db *DB
}

func NewWallpaperRepo(db *DB) *WallpaperRepo {
	return &WallpaperRepo{db: db}
}

func (r *WallpaperRepo) List(ctx context.Context) ([]WallpaperMeta, error) {
	rows, err := r.db.db.QueryContext(ctx, `
		SELECT id, label, mime_type, created_at
		FROM custom_wallpapers
		ORDER BY created_at ASC, id ASC;
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to list custom wallpapers: %w", err)
	}
	defer rows.Close()

	var result []WallpaperMeta
	for rows.Next() {
		var m WallpaperMeta
		if err := rows.Scan(&m.ID, &m.Label, &m.MimeType, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan custom wallpaper metadata: %w", err)
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating custom wallpapers: %w", err)
	}
	return result, nil
}

func (r *WallpaperRepo) Get(ctx context.Context, id string) (*WallpaperRecord, error) {
	var rec WallpaperRecord
	err := r.db.db.QueryRowContext(ctx, `
		SELECT id, label, mime_type, data, created_at
		FROM custom_wallpapers
		WHERE id = ?;
	`, id).Scan(&rec.ID, &rec.Label, &rec.MimeType, &rec.Data, &rec.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get custom wallpaper %s: %w", id, err)
	}
	return &rec, nil
}

func (r *WallpaperRepo) Save(ctx context.Context, rec WallpaperRecord) error {
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.db.ExecContext(ctx, `
		INSERT INTO custom_wallpapers (id, label, mime_type, data, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			label = excluded.label,
			mime_type = excluded.mime_type,
			data = excluded.data,
			created_at = excluded.created_at;
	`, rec.ID, rec.Label, rec.MimeType, rec.Data, rec.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to save custom wallpaper %s: %w", rec.ID, err)
	}
	return nil
}

func (r *WallpaperRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.db.ExecContext(ctx, "DELETE FROM custom_wallpapers WHERE id = ?;", id)
	if err != nil {
		return fmt.Errorf("failed to delete custom wallpaper %s: %w", id, err)
	}
	return nil
}

func (r *WallpaperRepo) PruneOldest(ctx context.Context, keep int, keepID string) error {
	if keep <= 0 {
		return nil
	}
	rows, err := r.db.db.QueryContext(ctx, `
		SELECT id
		FROM custom_wallpapers
		ORDER BY created_at DESC, id DESC;
	`)
	if err != nil {
		return fmt.Errorf("failed to query custom wallpapers for prune: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("failed to scan custom wallpaper id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed iterating custom wallpaper ids: %w", err)
	}
	if len(ids) <= keep {
		return nil
	}

	kept := 0
	var toDelete []string
	for _, id := range ids {
		if keepID != "" && id == keepID {
			kept++
		}
	}
	for _, id := range ids {
		if keepID != "" && id == keepID {
			continue
		}
		if kept < keep {
			kept++
			continue
		}
		toDelete = append(toDelete, id)
	}
	for _, id := range toDelete {
		if err := r.Delete(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
