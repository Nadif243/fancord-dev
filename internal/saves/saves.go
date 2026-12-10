// Package saves keeps one file per player and makes sure a crash, a double press or a bad write can only ever hurt one player, and never silently.
//
// What it promises:
//   - One file per player (players/<id>.json), so damage to one file is damage to one player.
//   - One lock per player: two things changing the same player wait for each other instead of overwriting each other.
//   - A write goes to a temporary file first and is then renamed over the real one (atomicfile), so a crash halfway leaves the old file whole.
//   - A file that cannot be read is NEVER overwritten: the player gets an error, and the file stays exactly as it is for a person to look at.
//   - A copy of the whole folder is made every day (see Backup).
package saves

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Nadif243/fancord-bot/internal/atomicfile"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// KeepBackupDays is how many daily backups are kept; older ones are deleted.
const KeepBackupDays = 14

// Store is the folder of player files.
type Store struct {
	players string // root/players
	backups string // root/backups

	mu    sync.Mutex             // guards locks
	locks map[string]*sync.Mutex // one lock per player ID; grows by one small entry per player, which is fine for a fan server

	write func(path string, data []byte) error // atomicfile.Write; a test swaps it to simulate a crash
}

// Open prepares the folder under root (for example data/galih), creating it if needed.
func Open(root string) (*Store, error) {
	s := &Store{
		players: filepath.Join(root, "players"),
		backups: filepath.Join(root, "backups"),
		locks:   map[string]*sync.Mutex{},
		write:   atomicfile.Write,
	}
	for _, dir := range []string{s.players, s.backups} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return s, nil
}

func (s *Store) path(userID string) string { return filepath.Join(s.players, userID+".json") }

// lockFor returns the lock of one player.
func (s *Store) lockFor(userID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.locks[userID]
	if !ok {
		l = &sync.Mutex{}
		s.locks[userID] = l
	}
	return l
}

// read loads one player's file. The bool says whether the file exists.
func (s *Store) read(userID string) (player.Player, bool, error) {
	data, err := os.ReadFile(s.path(userID))
	if errors.Is(err, fs.ErrNotExist) {
		return player.Player{}, false, nil
	}
	if err != nil {
		return player.Player{}, false, fmt.Errorf("read save of %s: %w", userID, err)
	}
	p, err := player.Decode(data)
	if err != nil {
		return player.Player{}, true, fmt.Errorf("save of %s (%s): %w", userID, s.path(userID), err)
	}
	if p.UserID != userID {
		return player.Player{}, true, fmt.Errorf("save of %s (%s): %w: it says it belongs to %s", userID, s.path(userID), player.ErrCorrupt, p.UserID)
	}
	return p, true, nil
}

// Get returns a copy of a player's record, and whether the player exists. It changes nothing.
func (s *Store) Get(userID string) (player.Player, bool, error) {
	if !player.ValidUserID(userID) {
		return player.Player{}, false, fmt.Errorf("%q is not a Discord user ID", userID)
	}
	l := s.lockFor(userID)
	l.Lock()
	defer l.Unlock()
	return s.read(userID)
}

// Update changes one player under their lock. fn gets a copy of the record (and whether the player exists; for a new player the copy is empty and fn must fill it in).
// If fn returns changed=true and no error, the copy is checked and written; otherwise nothing is written.
// Whatever happens, the file on disk is either the old one or the new one, whole.
func (s *Store) Update(userID string, fn func(p *player.Player, exists bool) (changed bool, err error)) error {
	if !player.ValidUserID(userID) {
		return fmt.Errorf("%q is not a Discord user ID", userID)
	}
	l := s.lockFor(userID)
	l.Lock()
	defer l.Unlock()

	work, exists, err := s.read(userID)
	if err != nil {
		return err // a damaged file is left alone
	}
	changed, err := fn(&work, exists)
	if err != nil || !changed {
		return err
	}
	if work.UserID != userID {
		return fmt.Errorf("refusing to save: the record says %q but the file is for %q", work.UserID, userID)
	}
	data, err := player.Encode(work)
	if err != nil {
		return err
	}
	if err := s.write(s.path(userID), data); err != nil {
		return fmt.Errorf("save player %s: %w", userID, err)
	}
	return nil
}

// IDs lists every player that has a save file, in order.
func (s *Store) IDs() ([]string, error) {
	entries, err := os.ReadDir(s.players)
	if err != nil {
		return nil, fmt.Errorf("list players: %w", err)
	}
	var ids []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".json") {
			continue // includes the .write-*.tmp files a crash can leave behind
		}
		ids = append(ids, strings.TrimSuffix(name, ".json"))
	}
	slices.Sort(ids)
	return ids, nil
}

// Backup copies every player file into backups/<day>, replacing that day's earlier copy, and deletes backups older than KeepBackupDays.
// Calling it again the same day is fine: the day's folder is simply refreshed. The copy is built in a temporary folder and renamed into place,
// so a crash leaves either the previous copy of the day or the new one, never a half-built folder.
func (s *Store) Backup(day string) error {
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return fmt.Errorf("backup day %q: %w", day, err)
	}
	tmp := filepath.Join(s.backups, "."+day+".tmp")
	if err := os.RemoveAll(tmp); err != nil { // what a crashed backup left behind
		return fmt.Errorf("clear %s: %w", tmp, err)
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", tmp, err)
	}
	ids, err := s.IDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		data, err := os.ReadFile(s.path(id)) // each file is whole at any moment, because writes are renames, so no lock is needed to copy it
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			_ = os.RemoveAll(tmp)
			return fmt.Errorf("back up %s: %w", id, err)
		}
		if err := os.WriteFile(filepath.Join(tmp, id+".json"), data, 0o644); err != nil {
			_ = os.RemoveAll(tmp)
			return fmt.Errorf("back up %s: %w", id, err)
		}
	}
	final := filepath.Join(s.backups, day)
	if err := os.RemoveAll(final); err != nil {
		return fmt.Errorf("replace %s: %w", final, err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf("finish backup %s: %w", day, err)
	}
	return s.prune()
}

// BackupZip refreshes today's disk backup and returns an in-memory .zip archive containing every player JSON file
// under players/<id>.json plus any existing extraFiles (placed at the archive root by basename, e.g. streams.json).
func (s *Store) BackupZip(day string, extraFiles ...string) ([]byte, int, error) {
	if err := s.Backup(day); err != nil {
		return nil, 0, err
	}
	ids, err := s.IDs()
	if err != nil {
		return nil, 0, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	count := 0
	for _, id := range ids {
		data, err := os.ReadFile(s.path(id))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			_ = zw.Close()
			return nil, 0, fmt.Errorf("zip read player %s: %w", id, err)
		}
		w, err := zw.Create("players/" + id + ".json")
		if err != nil {
			_ = zw.Close()
			return nil, 0, fmt.Errorf("zip entry %s: %w", id, err)
		}
		if _, err := w.Write(data); err != nil {
			_ = zw.Close()
			return nil, 0, fmt.Errorf("zip write %s: %w", id, err)
		}
		count++
	}
	for _, extra := range extraFiles {
		if extra == "" {
			continue
		}
		data, err := os.ReadFile(extra)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			_ = zw.Close()
			return nil, 0, fmt.Errorf("zip read %s: %w", extra, err)
		}
		w, err := zw.Create(filepath.Base(extra))
		if err != nil {
			_ = zw.Close()
			return nil, 0, fmt.Errorf("zip entry %s: %w", extra, err)
		}
		if _, err := w.Write(data); err != nil {
			_ = zw.Close()
			return nil, 0, fmt.Errorf("zip write %s: %w", extra, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, 0, fmt.Errorf("close backup zip: %w", err)
	}
	return buf.Bytes(), count, nil
}

// prune deletes the oldest daily backups beyond KeepBackupDays. Only folders named like a date are touched.
func (s *Store) prune() error {
	entries, err := os.ReadDir(s.backups)
	if err != nil {
		return fmt.Errorf("list backups: %w", err)
	}
	var days []string
	for _, e := range entries {
		if _, err := time.Parse(time.DateOnly, e.Name()); err == nil && e.IsDir() {
			days = append(days, e.Name())
		}
	}
	slices.Sort(days) // dates sort correctly as text
	for len(days) > KeepBackupDays {
		if err := os.RemoveAll(filepath.Join(s.backups, days[0])); err != nil {
			return fmt.Errorf("delete old backup %s: %w", days[0], err)
		}
		days = days[1:]
	}
	return nil
}

// RunBackups makes a backup now and then again every `every` until ctx ends, so today's backup is never much older than that.
func (s *Store) RunBackups(ctx context.Context, now func() time.Time, every time.Duration, log *slog.Logger) {
	run := func() {
		day := wib.Day(now())
		if err := s.Backup(day); err != nil {
			log.Error("game backup failed", "day", day, "err", err)
			return
		}
		log.Info("game backup done", "day", day)
	}
	run()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
