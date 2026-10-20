package sandbox

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJournalRestartNeverReplaysUnknown(t *testing.T) {
	dir := t.TempDir()
	j, e := OpenJournal(dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = j.save(Operation{OperationID: "interrupted-op", RequestHash: "frozen", State: "running"}); e != nil {
		t.Fatal(e)
	}
	if _, e = OpenJournal(dir); ErrorCode(e) != "journal_locked" {
		t.Fatal("second daemon obtained same journal")
	}
	j.Close()
	j, e = OpenJournal(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	o, e := j.load("interrupted-op")
	if e != nil || o.State != "unknown" {
		t.Fatal(o, e)
	}
}

type countingDriver struct {
	count atomic.Int32
	stops atomic.Int32
	stop  chan struct{}
}

func (d *countingDriver) ProfileDigest() string { return "test-only" }
func (d *countingDriver) Execute(ctx context.Context, r Request) (Operation, error) {
	d.count.Add(1)
	<-ctx.Done()
	return Operation{OperationID: r.OperationID, State: "cancelled", TerminationProven: true}, nil
}
func (d *countingDriver) Stop(context.Context, string) error { d.stops.Add(1); return nil }

func TestRestartUnknownCanStopOriginalWithoutExecution(t *testing.T) {
	j, e := OpenJournal(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	if e = j.save(Operation{OperationID: "orphan-op", State: "unknown", RequestHash: "frozen"}); e != nil {
		t.Fatal(e)
	}
	d := &countingDriver{}
	s, e := NewService(j, d, "synthetic-token-is-at-least-32-bytes")
	if e != nil {
		t.Fatal(e)
	}
	o, e := s.Cancel(context.Background(), "orphan-op")
	if e != nil || o.State != "cancelled" || !o.TerminationProven || d.count.Load() != 0 || d.stops.Load() != 1 {
		t.Fatal(o, e, d.count.Load(), d.stops.Load())
	}
}

func TestCapacityRejectionIsDurableAndNeverBecomesUnknown(t *testing.T) {
	j, e := OpenJournal(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	d := &countingDriver{}
	s, e := NewService(j, d, "synthetic-token-is-at-least-32-bytes")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	defer s.Shutdown(ctx)
	r := sampleRequest(t)
	for _, id := range []string{"first", "second"} {
		r.OperationID = id
		if _, e = s.Start(ctx, r); e != nil {
			t.Fatal(e)
		}
	}
	r.OperationID = "third"
	o, e := s.Start(ctx, r)
	if e != nil || o.State != "failed" || o.ErrorCode != "resource_exhausted" || !o.TerminationProven {
		t.Fatal(o, e)
	}
	got, e := s.Get(ctx, "third")
	if e != nil || got.State != o.State || got.RequestHash != o.RequestHash {
		t.Fatal(got, e)
	}
	again, e := s.Start(ctx, r)
	if e != nil || again.State != "failed" {
		t.Fatal(again, e)
	}
	if d.count.Load() > 2 {
		t.Fatal("rejected operation executed")
	}
}
func TestConcurrentJournalDedupAndCancel(t *testing.T) {
	j, e := OpenJournal(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	d := &countingDriver{}
	s, e := NewService(j, d, "synthetic-token-is-at-least-32-bytes")
	if e != nil {
		t.Fatal(e)
	}
	r := sampleRequest(t)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := s.Start(context.Background(), r); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	r.Manifest.Files[0].AssetID = "different-source"
	if _, e = s.Start(context.Background(), r); ErrorCode(e) != "idempotency_conflict" {
		t.Fatal("ID request mismatch not rejected")
	}
	if _, e = s.Cancel(context.Background(), r.OperationID); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s.Shutdown(ctx)
	if d.count.Load() > 1 {
		t.Fatal("duplicate start", d.count.Load())
	}
	o, e := s.Get(ctx, r.OperationID)
	if e != nil || o.State != "cancelled" {
		t.Fatal(o, e)
	}
}
func TestFrozenImportRejectsLinksAndUnexpectedFiles(t *testing.T) {
	dir := t.TempDir()
	if e := os.Symlink("/etc/passwd", filepath.Join(dir, "report.json")); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "contact-sheet.png"), []byte("fake"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := ImportFrozen(dir, sampleRequest(t)); e == nil {
		t.Fatal("symlink was followed")
	}
	if e := os.Remove(filepath.Join(dir, "report.json")); e != nil {
		t.Fatal(e)
	}
	source := filepath.Join(t.TempDir(), "source")
	if e := os.WriteFile(source, []byte("fake"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Link(source, filepath.Join(dir, "report.json")); e != nil {
		t.Fatal(e)
	}
	if _, _, e := ImportFrozen(dir, sampleRequest(t)); e == nil {
		t.Fatal("hardlink accepted")
	}
}
func TestRealRunscMediaInspect(t *testing.T) {
	path := os.Getenv("ORAFO_SANDBOX_RUNSC_PROFILE")
	if path == "" {
		t.Skip("explicit verified Linux runsc profile required; not an isolation pass")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var cfg DriverConfig
	if e = json.Unmarshal(b, &cfg); e != nil {
		t.Fatal(e)
	}
	cfg.Root = t.TempDir()
	d, e := NewRunscDriver(cfg)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	o, e := d.Execute(ctx, sampleRequest(t))
	if e != nil || o.State != "succeeded" || !o.Sealed || !o.TerminationProven {
		t.Fatalf("actual runsc failed: state=%s code=%s err=%v; private root %s", o.State, o.ErrorCode, e, cfg.Root)
	}
	if _, e := ValidateOutputs(sampleRequest(t), o.Report, o.ContactSheet); e != nil {
		t.Fatal(e)
	}
}
