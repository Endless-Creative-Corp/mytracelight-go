package mytracelightsql

import (
	"database/sql/driver"
	"sync/atomic"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

// mytracelightTx wraps a driver.Tx. It also holds the current active span of
// the transaction. On Commit/Rollback the span is set to nil.
type mytracelightTx struct {
	tx   driver.Tx
	span atomic.Pointer[mytracelight.Span]
}

func newTx(tx driver.Tx, span *mytracelight.Span) *mytracelightTx {
	t := &mytracelightTx{tx: tx}
	t.span.Store(span)
	return t
}

// Commit implements driver.Tx.
func (t *mytracelightTx) Commit() error {
	err := t.tx.Commit()
	t.finish(err, mytracelight.SpanStatusOK)
	return err
}

// Rollback implements driver.Tx.
func (t *mytracelightTx) Rollback() error {
	err := t.tx.Rollback()
	t.finish(err, mytracelight.SpanStatusAborted)
	return err
}

// spanOrNil returns the transaction span of an active transaction or nil.
func (t *mytracelightTx) spanOrNil() *mytracelight.Span {
	if t == nil {
		return nil
	}
	return t.span.Load()
}

func (t *mytracelightTx) finish(err error, status mytracelight.SpanStatus) {
	if t == nil {
		return
	}
	span := t.span.Swap(nil)
	if span == nil {
		return
	}
	if err != nil {
		span.Status = mytracelight.SpanStatusInternalError
	} else {
		span.Status = status
	}
	span.Finish()
}
