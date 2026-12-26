package homework

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// ErrNotFound means no homework has the given ID.
var ErrNotFound = errors.New("homework not found")

// Store keeps the homework in one JSON file. A file it can't read is an error
// and is never overwritten.
type Store struct {
	path string
	mu   sync.Mutex
}

// NewStore keeps homework in the file at path, created with the first item.
func NewStore(path string) *Store { return &Store{path: path} }

// DefaultPath is where the homework lives:
// ~/Library/Application Support/personalspace/homework.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding the folder for the homework file: %w", err)
	}
	return filepath.Join(dir, "personalspace", "homework.json"), nil
}

type file struct {
	Items []Item `json:"items"`
	// CalendarID is the Google calendar the Homework is copied to; blank before the first copy.
	CalendarID string `json:"googleCalendarId,omitempty"`
}

// List returns every item, oldest first.
func (s *Store) List() ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.read()
	return f.Items, err
}

// CalendarID returns the Google calendar the Homework is copied to, or blank.
func (s *Store) CalendarID() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.read()
	return f.CalendarID, err
}

// SetCalendarID remembers the Google calendar the Homework is copied to.
func (s *Store) SetCalendarID(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.read()
	if err != nil {
		return err
	}
	f.CalendarID = id
	return s.write(f)
}

// Add saves a new item and returns it.
func (s *Store) Add(d Details, now time.Time) (Item, error) {
	it := Item{ID: rand.Text(), Details: d, CreatedAt: now}
	err := s.update(func(items []Item) ([]Item, error) { return append(items, it), nil })
	return it, err
}

// SetDone marks an item done, or to do again.
func (s *Store) SetDone(id string, done bool) error {
	return s.update(func(items []Item) ([]Item, error) {
		i := indexOf(items, id)
		if i < 0 {
			return nil, ErrNotFound
		}
		items[i].Done = done
		return items, nil
	})
}

// Delete removes an item for good.
func (s *Store) Delete(id string) error {
	return s.update(func(items []Item) ([]Item, error) {
		i := indexOf(items, id)
		if i < 0 {
			return nil, ErrNotFound
		}
		return slices.Delete(items, i, i+1), nil
	})
}

func indexOf(items []Item, id string) int {
	return slices.IndexFunc(items, func(it Item) bool { return it.ID == id })
}

func (s *Store) update(change func([]Item) ([]Item, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.read()
	if err != nil {
		return err
	}
	if f.Items, err = change(f.Items); err != nil {
		return err
	}
	return s.write(f)
}

func (s *Store) read() (file, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return file{}, nil
	}
	if err != nil {
		return file{}, fmt.Errorf("reading the homework file: %w", err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return file{}, fmt.Errorf("homework file %s: %w", s.path, err)
	}
	return f, nil
}

// write replaces the file in one step, so a crash never leaves half a file.
func (s *Store) write(f file) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("writing the homework file: %w", err)
		}
	}()
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".homework-*.json") // readable by the owner only
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails harmlessly once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
