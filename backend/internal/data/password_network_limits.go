package data

import (
	"context"
	"net"
	"time"

	"orafo/internal/domain"
)

const (
	passwordNetworkMaximum = 40
	passwordGlobalMaximum  = 400
	passwordNetworkWindow  = 15 * time.Minute
)

// passwordNetworkKey uses the verified transport source supplied by the HTTP
// boundary, never request headers. IPv6 privacy addresses share their /64 budget.
// An unavailable source shares one conservative bucket instead of bypassing it.
func passwordNetworkKey(peer string) string {
	source := "unknown"
	if ip := net.ParseIP(peer); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			source = v4.String()
		} else {
			source = ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
		}
	}
	return "password:peer:" + Hash(source)
}

// ClaimPasswordNetworkAttempt bounds public password work across API replicas
// before bcrypt. It supplements the existing per-name eight-attempt window;
// success does not erase network/global pressure. Reuse the durable auth limiter
// table with separate buckets, without changing contact-code limits or secrets.
func (s *Store) ClaimPasswordNetworkAttempt(ctx context.Context, peer string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return err
	}
	allowed, err := contactClaimLimits(ctx, tx, now,
		contactLimit{passwordNetworkKey(peer), passwordNetworkMaximum, passwordNetworkWindow, 0},
		contactLimit{"password:global", passwordGlobalMaximum, passwordNetworkWindow, 0})
	if err != nil {
		return err
	}
	if !allowed {
		return domain.E("rate_limited", "此网络或服务的密码尝试过于频繁，请十五分钟后再试")
	}
	// Expired source rows cannot grow forever under rotating source addresses.
	// Only password buckets are touched, and each request does bounded cleanup.
	if _, err = tx.Exec(ctx, `DELETE FROM auth_contact_limits WHERE key IN (SELECT key FROM auth_contact_limits WHERE key LIKE 'password:peer:%' AND window_start < $1::timestamptz - interval '2 days' LIMIT 100)`, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
