package api

import (
	"fmt"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/project"
)

const BorrowedSnapshotID SnapshotID = 1
const BorrowedProjectID project.Handle = 1

type borrowedProgram struct {
	program    *compiler.Program
	checker    *checker.Checker
	checkedAll bool
}

// NewBorrowedProgramSession exposes queries on exactly one caller-owned program.
// The caller must lend the checker belonging to program and keep their lease
// alive and exclusive until Close. Queries are synchronous. The session owns
// only its semantic handle tables; it cannot create, update, or release the
// underlying Program, Checker, or Project.
func NewBorrowedProgramSession(program *compiler.Program, leased *checker.Checker) *Session {
	return &Session{
		useBinaryResponses: true,
		sourceFileLeases:   make(map[SourceFileLeaseID]*project.SourceFileLease),
		snapshots: map[SnapshotID]*snapshotData{
			BorrowedSnapshotID: {
				handle:                  BorrowedSnapshotID,
				borrowed:                &borrowedProgram{program: program, checker: leased},
				symbolRegistry:          make(map[SymbolID]*ast.Symbol),
				symbolCanonicalProjects: make(map[SymbolID]project.Handle),
				projectRegistries:       make(map[project.Handle]*projectRegistryData),
			},
		},
	}
}

func (s *Session) admitBorrowedQuery(method string) error {
	if _, err := s.getSnapshotData(BorrowedSnapshotID); err != nil {
		return err
	}
	switch Method(method) {
	case MethodRelease, MethodCreateSnapshot, MethodUpdateSnapshot, MethodGetCurrentLanguageServerSnapshot,
		MethodParseConfigFile, MethodGetDefaultProjectForFile,
		MethodGetReferencesToSymbolInFile, MethodGetReferencedSymbolsForNode, MethodGetSignatureUsages,
		MethodGetCompletionsAtPosition, MethodStartCPUProfile, MethodStopCPUProfile, MethodSaveHeapProfile,
		MethodGetSuggestionDiagnostics, MethodGetDeclarationDiagnostics:
		return fmt.Errorf("%w: %s is unavailable for a borrowed program", ErrClientError, method)
	}
	return nil
}
