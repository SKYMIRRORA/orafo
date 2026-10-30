package data

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPasswordNetworkSourceCanonicalization(t *testing.T) {
	for _, tc := range []struct{ left, right string }{
		{"198.51.100.4", "::ffff:198.51.100.4"},
		{"2001:db8:1234:5678::1", "2001:db8:1234:5678:ffff::123"},
		{"", "unknown"},
		{"not-an-address", "unknown"},
	} {
		if passwordNetworkKey(tc.left) != passwordNetworkKey(tc.right) {
			t.Errorf("equivalent transport sources split their attempt budget: %+v", tc)
		}
	}
	if passwordNetworkKey("198.51.100.4") == passwordNetworkKey("198.51.100.5") ||
		passwordNetworkKey("2001:db8:1234:5678::1") == passwordNetworkKey("2001:db8:1234:5679::1") {
		t.Fatal("independent networks share their source bucket")
	}
	if strings.Contains(passwordNetworkKey("198.51.100.4"), "198.51.100.4") {
		t.Fatal("raw source address retained in limiter key")
	}
}

func TestPasswordNetworkLimitsPersistAcrossPoolsAndConcurrentBursts(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	pool, err := pgxpool.NewWithConfig(ctx, s.Pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	second := &Store{Pool: pool}
	const total = passwordNetworkMaximum + 8
	results := make([]error, total)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range total {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			store := s
			if i%2 == 0 {
				store = second
			}
			results[i] = store.ClaimPasswordNetworkAttempt(ctx, "2001:db8:1234:5678::1")
		}(i)
	}
	close(start)
	wg.Wait()
	accepted, limited := 0, 0
	for _, result := range results {
		if result == nil {
			accepted++
		} else if errorCode(result) == "rate_limited" {
			limited++
		} else {
			t.Fatal(result)
		}
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT hits FROM auth_contact_limits WHERE key='password:global'`).Scan(&hits); err != nil || hits != passwordNetworkMaximum || accepted != passwordNetworkMaximum || limited != 8 {
		t.Fatal("parallel network/global reservation mismatch", accepted, limited, hits, err)
	}
	// A privacy-address change and a fresh API pool cannot reset the same /64.
	if err := second.ClaimPasswordNetworkAttempt(ctx, "2001:db8:1234:5678::2"); errorCode(err) != "rate_limited" {
		t.Fatal(err)
	}
	if err := second.ClaimPasswordNetworkAttempt(ctx, "2001:db8:1234:5679::2"); err != nil {
		t.Fatal("independent network was rejected below the global limit", err)
	}
}

func TestPasswordNetworkGlobalWindowCleanupAndIndependentContactBudget(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.ClaimPasswordNetworkAttempt(ctx, "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE auth_contact_limits SET hits=$1 WHERE key='password:global'`, passwordGlobalMaximum-1); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPasswordNetworkAttempt(ctx, "198.51.100.2"); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPasswordNetworkAttempt(ctx, "198.51.100.3"); errorCode(err) != "rate_limited" {
		t.Fatal("rotating networks bypassed the global password limit", err)
	}
	var exists bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_contact_limits WHERE key=$1)`, passwordNetworkKey("198.51.100.3")).Scan(&exists); err != nil || exists {
		t.Fatal("rejected attempt partially charged a fresh source", exists, err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE auth_contact_limits SET window_start=clock_timestamp()-interval '16 minutes'; INSERT INTO auth_contact_limits(key,hits,window_start) VALUES('send:global',7,clock_timestamp()-interval '3 days'),('password:peer:expired',1,clock_timestamp()-interval '3 days')`); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPasswordNetworkAttempt(ctx, "198.51.100.1"); err != nil {
		t.Fatal("expired window did not recover", err)
	}
	var global, source, contact, expired int
	if err := s.Pool.QueryRow(ctx, `SELECT
		(SELECT hits FROM auth_contact_limits WHERE key='password:global'),
		(SELECT hits FROM auth_contact_limits WHERE key=$1),
		(SELECT hits FROM auth_contact_limits WHERE key='send:global'),
		(SELECT count(*) FROM auth_contact_limits WHERE key='password:peer:expired')`, passwordNetworkKey("198.51.100.1")).Scan(&global, &source, &contact, &expired); err != nil || global != 1 || source != 1 || contact != 7 || expired != 0 {
		t.Fatal("window reset, contact isolation or bounded cleanup failed", global, source, contact, expired, err)
	}
}
