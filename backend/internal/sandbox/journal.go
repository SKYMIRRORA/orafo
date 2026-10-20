package sandbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Journal is held exclusively by one daemon. Records survive restarts; an
// interrupted record becomes unknown and is never implicitly executed again.
type Journal struct {
	root string
	mu   sync.Mutex
	lock *os.File
}

func OpenJournal(root string) (*Journal, error) {
	if !filepath.IsAbs(root) {
		return nil, failure("journal_unavailable")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	f, err := lockJournal(filepath.Join(root, "daemon.lock"))
	if err != nil {
		return nil, err
	}
	j := &Journal{root: root, lock: f}
	entries, err := os.ReadDir(root)
	if err != nil {
		j.Close()
		return nil, err
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		b, e := os.ReadFile(filepath.Join(root, entry.Name()))
		if e != nil {
			j.Close()
			return nil, e
		}
		var o Operation
		if json.Unmarshal(b, &o) != nil || !ValidateID(o.OperationID) {
			j.Close()
			return nil, failure("journal_corrupt")
		}
		if !o.Terminal() {
			o.State = "unknown"
			o.ErrorCode = "operation_unknown"
			if e = j.save(o); e != nil {
				j.Close()
				return nil, e
			}
		}
	}
	return j, nil
}
func (j *Journal) Close() error {
	if j.lock == nil {
		return nil
	}
	return unlockJournal(j.lock)
}
func (j *Journal) load(id string) (Operation, error) {
	var o Operation
	if !ValidateID(id) {
		return o, failure("input_invalid")
	}
	b, e := os.ReadFile(filepath.Join(j.root, id+".json"))
	if errors.Is(e, os.ErrNotExist) {
		return o, failure("operation_unknown")
	}
	if e != nil {
		return o, e
	}
	if json.Unmarshal(b, &o) != nil || o.OperationID != id {
		return o, failure("journal_corrupt")
	}
	return o, nil
}
func (j *Journal) save(o Operation) error {
	b, e := json.Marshal(o)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(j.root, "record-*.tmp")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = os.Rename(name, filepath.Join(j.root, o.OperationID+".json")); e != nil {
		return e
	}
	return syncDirectory(j.root)
}
