package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Package-private transactional bridge for implemented domain profiles only.
// HTTP callers cannot supply hooks or arbitrarily invoke an original command.
// Each concrete bridge must resolve its parent from a durable operation before
// the project lock, then revalidate that complete reservation under the locks.
type domainCommandBridge interface {
	lockParent(context.Context, pgx.Tx, Principal, domain.Command) error
	before(context.Context, pgx.Tx, Principal, domain.Command, domain.Row) error
	prepare(*commandTx)
	verifyChanges(*commandTx) error
	finish(context.Context, pgx.Tx, Principal, domain.Command, []byte, domain.Result) error
}

func rejectReservedDomainCommand(ctx context.Context, tx pgx.Tx, id string) error {
	if err := rejectReservedSetterApplyCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedDramaDirectorCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedDramaScriptCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedInterviewCommand(ctx, tx, id); err != nil {
		return err
	}
	if e := rejectReservedLongVideoCommand(ctx, tx, id); e != nil {
		return e
	}
	if err := rejectReservedComicCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedResearchCommand(ctx, tx, id); err != nil {
		return err
	}
	// New profiles add their actual reservation guard here when implemented.
	// No parent lock is taken on the ordinary command path.
	if err := rejectReservedCharacterCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedStoryCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedProductVisualCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedNarrationCommand(ctx, tx, id); err != nil {
		return err
	}
	if err := rejectReservedReferenceVideoCommand(ctx, tx, id); err != nil {
		return err
	}
	return rejectReservedSeriesCommand(ctx, tx, id)
}
