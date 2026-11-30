package pilot

import (
	"context"
	"errors"
	"os"
	"sync"

	"github.com/waltwang/nestworth-go/internal/infrastructure/backup"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
)

// ErrStartupRecovery marks failures in the shared startup restore sequence.
var ErrStartupRecovery = errors.New("the local restore could not be reconciled")

// Session owns a writable database and its shared Wails instance lock.
type Session struct {
	DB           *sqlite.DB
	CashReceipts *CashReceiptStore
	close        func() error
}

// Close checkpoints and closes the database before releasing its lock.
// Callers must first stop work that uses the database.
func (s *Session) Close() error { return s.close() }

func OpenSession(ctx context.Context, paths Paths) (*Session, error) {
	session, blocked, err := OpenStartup(ctx, paths)
	if err != nil {
		return nil, err
	}
	if blocked != nil {
		return nil, errors.Join(blocked, session.Close())
	}
	return session, nil
}

// OpenStartup retains the instance lock even if recovery reconciliation or
// database verification fails. Only a process holding that lock may offer
// Restore in a blocked window. A fatal error means there is no such lock.
func OpenStartup(ctx context.Context, paths Paths) (session *Session, blocked error, fatal error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	unlock, err := backup.AcquireInstanceLock(paths.database)
	if err != nil {
		return nil, nil, err
	}
	session = &Session{}
	session.close = sync.OnceValue(func() error {
		return errors.Join(session.closeDatabase(false), unlock())
	})
	if err := backup.ReconcileOnStartup(paths.database, settings.NewStore(paths.settings)); err != nil {
		return session, errors.Join(ErrStartupRecovery, err), nil
	}
	db, err := sqlite.Open(paths.database)
	if err != nil {
		return session, err, nil
	}
	info, _ := os.Stat(paths.database)
	session.DB = db
	session.CashReceipts = &CashReceiptStore{paths: paths, verified: info, db: db}
	return session, nil, nil
}

// DropDatabase retires a partially started session while retaining its lock
// for blocked recovery. It is also safe after Recovery has closed the handle.
// The caller must have joined every worker that uses the database first.
func (s *Session) DropDatabase() error {
	return s.closeDatabase(true)
}

func (s *Session) closeDatabase(drop bool) error {
	if receipts := s.CashReceipts; receipts != nil {
		receipts.mu.Lock()
		receipts.closed = true
		receipts.mu.Unlock()
	}
	db := s.DB
	// Keep the closed receipt handle available to reject stale callers.
	// A normally closed session also retains its database path for
	// callers that reopen the same profile. Blocked startup drops it.
	if drop {
		s.DB = nil
	}
	if db == nil || db.SQL == nil {
		return nil
	}
	return errors.Join(db.CheckpointWAL(context.Background()), db.Close())
}
