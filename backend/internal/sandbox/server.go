package sandbox

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Service struct {
	journal *Journal
	driver  Driver
	token   string
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	slots   chan struct{}
}

func NewService(j *Journal, d Driver, token string) (*Service, error) {
	if j == nil || d == nil || len(token) < 32 {
		return nil, failure("sandbox_unavailable")
	}
	return &Service{journal: j, driver: d, token: token, cancels: map[string]context.CancelFunc{}, slots: make(chan struct{}, 2)}, nil
}
func (s *Service) Start(ctx context.Context, r Request) (Operation, error) {
	h, e := Validate(r)
	if e != nil {
		return Operation{}, e
	}
	if named, ok := s.driver.(interface{ ProfileName() string }); ok && named.ProfileName() != RequestProfile(r) {
		return Operation{}, failure("profile_unsupported")
	}
	s.journal.mu.Lock()
	defer s.journal.mu.Unlock()
	o, e := s.journal.load(r.OperationID)
	if e == nil {
		if o.RequestHash != h {
			return Operation{}, failure("idempotency_conflict")
		}
		return o, nil
	}
	if ErrorCode(e) != "operation_unknown" {
		return Operation{}, e
	}
	if _, e = os.Stat(s.journal.root + "/" + r.OperationID + ".json"); !errors.Is(e, os.ErrNotExist) {
		return Operation{}, failure("journal_corrupt")
	}
	select {
	case s.slots <- struct{}{}:
	default:
		// Admission rejection must be durable after the caller's SendCommit.
		o = Operation{OperationID: r.OperationID, RequestHash: h, State: "failed", ProfileDigest: s.driver.ProfileDigest(), ErrorCode: "resource_exhausted", TerminationProven: true}
		if e = s.journal.save(o); e != nil {
			return Operation{}, e
		}
		return o, nil
	}
	o = Operation{OperationID: r.OperationID, RequestHash: h, State: "queued", ProfileDigest: s.driver.ProfileDigest()}
	if e = s.journal.save(o); e != nil {
		<-s.slots
		return Operation{}, e
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancels[r.OperationID] = cancel
	s.mu.Unlock()
	go s.execute(runCtx, r)
	return o, nil
}
func (s *Service) execute(ctx context.Context, r Request) {
	defer func() { <-s.slots; s.mu.Lock(); delete(s.cancels, r.OperationID); s.mu.Unlock() }()
	s.journal.mu.Lock()
	o, e := s.journal.load(r.OperationID)
	if e != nil || o.State == "cancelled" {
		s.journal.mu.Unlock()
		return
	}
	if o.State == "cancelling" || ctx.Err() != nil {
		o.State = "cancelled"
		o.TerminationProven = true
		_ = s.journal.save(o)
		s.journal.mu.Unlock()
		return
	}
	o.State = "running"
	e = s.journal.save(o)
	s.journal.mu.Unlock()
	if e != nil {
		return
	}
	out, e := s.driver.Execute(ctx, r)
	if e != nil {
		out = Operation{OperationID: r.OperationID, RequestHash: o.RequestHash, ProfileDigest: o.ProfileDigest, State: "unknown", ErrorCode: ErrorCode(e)}
	}
	out.OperationID = r.OperationID
	out.RequestHash = o.RequestHash
	out.ProfileDigest = o.ProfileDigest
	s.journal.mu.Lock()
	defer s.journal.mu.Unlock()
	current, loadErr := s.journal.load(r.OperationID)
	if loadErr != nil {
		return
	}
	if current.State == "cancelling" {
		out.State = "cancelled"
		out.ErrorCode = ""
		out.Report = nil
		out.ContactSheet = nil
		out.ReportSHA256 = ""
		out.ContactSheetSHA256 = ""
		out.Outputs = nil
		if !out.TerminationProven {
			out.State = "unknown"
			out.ErrorCode = "termination_unknown"
		}
	}
	_ = s.journal.save(out)
}
func (s *Service) Get(ctx context.Context, id string) (Operation, error) {
	s.journal.mu.Lock()
	defer s.journal.mu.Unlock()
	return s.journal.load(id)
}
func (s *Service) Cancel(ctx context.Context, id string) (Operation, error) {
	s.journal.mu.Lock()
	o, e := s.journal.load(id)
	if e != nil {
		s.journal.mu.Unlock()
		return o, e
	}
	if o.Terminal() && (o.State != "unknown" || o.TerminationProven) {
		s.journal.mu.Unlock()
		return o, nil
	}
	o.State = "cancelling"
	e = s.journal.save(o)
	s.journal.mu.Unlock()
	if e != nil {
		return o, e
	}
	s.mu.Lock()
	cancel := s.cancels[id]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	} else {
		stopCtx, stopCancel := context.WithTimeout(ctx, 15*time.Second)
		stopErr := s.driver.Stop(stopCtx, id)
		stopCancel()
		s.journal.mu.Lock()
		defer s.journal.mu.Unlock()
		current, readErr := s.journal.load(id)
		if readErr != nil {
			return o, readErr
		}
		if stopErr != nil {
			current.State = "unknown"
			current.ErrorCode = ErrorCode(stopErr)
		} else {
			current.State = "cancelled"
			current.ErrorCode = ""
			current.TerminationProven = true
		}
		current.Report = nil
		current.ContactSheet = nil
		current.ReportSHA256 = ""
		current.ContactSheetSHA256 = ""
		current.Outputs = nil
		if e = s.journal.save(current); e != nil {
			return current, e
		}
		return current, nil
	}
	return o, nil
}
func (s *Service) Shutdown(ctx context.Context) {
	s.mu.Lock()
	for _, c := range s.cancels {
		c()
	}
	s.mu.Unlock()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if len(s.slots) == 0 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1 {
		writeHTTPError(w, failure("unauthorized"))
		return
	}
	if r.URL.RawQuery != "" {
		writeHTTPError(w, failure("input_invalid"))
		return
	}
	var o Operation
	var e error
	if r.URL.Path == "/v1/capabilities" && r.Method == "GET" {
		profile := Profile
		if named, ok := s.driver.(interface{ ProfileName() string }); ok {
			profile = named.ProfileName()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"profile": profile, "profileDigest": s.driver.ProfileDigest(), "network": "none", "maxFiles": 16, "maxInputBytes": MaxInputBytes})
		return
	}
	if r.URL.Path == "/v1/operations" && r.Method == "POST" {
		r.Body = http.MaxBytesReader(w, r.Body, (MaxInputBytes*4/3)+(1<<20))
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		var in Request
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			writeHTTPError(w, failure("input_invalid"))
			return
		}
		o, e = s.Start(r.Context(), in)
	} else if strings.HasPrefix(r.URL.Path, "/v1/operations/") {
		p := strings.TrimPrefix(r.URL.Path, "/v1/operations/")
		if r.Method == "GET" && !strings.Contains(p, "/") {
			o, e = s.Get(r.Context(), p)
		} else if r.Method == "POST" && strings.HasSuffix(p, "/cancel") {
			o, e = s.Cancel(r.Context(), strings.TrimSuffix(p, "/cancel"))
		} else {
			e = failure("input_invalid")
		}
	} else {
		e = failure("input_invalid")
	}
	if e != nil {
		writeHTTPError(w, e)
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(o)
}
func writeHTTPError(w http.ResponseWriter, e error) {
	code := ErrorCode(e)
	status := http.StatusServiceUnavailable
	switch code {
	case "unauthorized":
		status = 401
	case "input_invalid":
		status = 400
	case "idempotency_conflict":
		status = 409
	case "resource_exhausted":
		status = 429
	case "operation_unknown":
		status = 404
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Error{Code: code, Message: code})
}
