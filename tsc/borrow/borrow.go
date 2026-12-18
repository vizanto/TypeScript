// Package borrow re-exports the host-facing borrowed-program API. It
// does not implement queries or own any TypeScript Program or Checker.
package borrow

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/internal/api"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
)

const SnapshotID = api.BorrowedSnapshotID
const ProjectID = api.BorrowedProjectID

type Binary = api.RawBinary

type Session struct{ inner *api.Session }

func Open(program *compiler.Program, leased *checker.Checker) *Session {
	return &Session{inner: api.NewBorrowedProgramSession(program, leased)}
}

func (s *Session) Query(ctx context.Context, method string, raw []byte) (any, error) {
	return s.inner.HandleRequest(ctx, method, raw)
}

func (s *Session) Close() { s.inner.Close() }
