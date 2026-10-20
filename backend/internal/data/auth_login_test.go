package data

import (
	"context"
	"strings"
	"sync"
	"testing"
)

func TestLoginFailureWindow(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if _, err := s.Login(ctx, "test-owner", "wrong-password-xx"); err == nil || errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE auth_login_failures SET hits=8 WHERE name_key='test-owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "Test-Owner", "test-password-1234"); err == nil || errorCode(err) != "rate_limited" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key='test-owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "test-owner", "test-password-1234"); err != nil {
		t.Fatal(err)
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='test-owner'`).Scan(&hits); err != nil || hits != 0 {
		t.Fatal(hits, err)
	}
}

func TestLoginBurstStopsBeforePasswordHash(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	const n = 16
	codes := make([]string, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := s.Login(ctx, "test-owner", "wrong-password-xx")
			codes[i] = errorCode(err)
		}(i)
	}
	close(start)
	wg.Wait()
	denied, limited := 0, 0
	for _, code := range codes {
		switch code {
		case "unauthenticated":
			denied++
		case "rate_limited":
			limited++
		default:
			t.Fatal(codes)
		}
	}
	if denied != 8 || limited != n-8 {
		t.Fatal(denied, limited, codes)
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT hits FROM auth_login_failures WHERE name_key='test-owner'`).Scan(&hits); err != nil || hits != 8 {
		t.Fatal(hits, err)
	}
}

func TestLoginRejectsOversizedNameWithoutLookup(t *testing.T) {
	_, err := (&Store{}).Login(context.Background(), strings.Repeat("名", 101), "test-password-1234")
	if err == nil || errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	_, err = (&Store{}).Login(context.Background(), "test-owner", "")
	if err == nil || errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
}
