package api

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/project"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/projecttestutil"
	"gotest.tools/v3/assert"
)

func TestBorrowedProgramUsesExactCheckerAndSource(t *testing.T) {
	if !bundled.Embedded {
		t.Skip("bundled files are not embedded")
	}
	ctx := context.Background()
	const config = "/virtual/projects/p/tsconfig.json"
	const path = "/virtual/projects/p/entry.ts"
	const source = `export const marker = "borrowed-only";`
	files := map[string]any{config: `{"compilerOptions":{"strict":true}}`, path: source}
	init, _ := projecttestutil.GetSessionInitOptions(files, &project.SessionOptions{
		CurrentDirectory:   "/virtual/projects/p",
		DefaultLibraryPath: bundled.LibPath(),
	}, nil)
	owner := project.NewSession(init)
	defer owner.Close()
	owner.DidOpenFile(ctx, "file://"+path, 1, source, lsproto.LanguageKindTypeScript)
	ordinary := NewLSPSession(owner, nil)
	defer ordinary.Close()
	state, err := ordinary.handleGetCurrentLanguageServerSnapshot(ctx, &GetCurrentLanguageServerSnapshotParams{})
	assert.NilError(t, err)
	assert.Equal(t, len(state.Projects), 1)
	sd, err := ordinary.getSnapshotData(state.Snapshot)
	assert.NilError(t, err)
	program, err := sd.getProgram(state.Projects[0].Handle)
	assert.NilError(t, err)
	check, release := program.GetTypeChecker(ctx)
	defer release()
	borrowed := NewBorrowedProgramSession(program, check)
	defer borrowed.Close()
	setup, err := borrowed.setupChecker(ctx, BorrowedSnapshotID, BorrowedProjectID)
	assert.NilError(t, err)
	assert.Equal(t, setup.program, program)
	assert.Equal(t, setup.checker, check)
	setup.done()
	initResp, err := borrowed.HandleRequest(ctx, string(MethodInitialize), []byte(`{}`))
	assert.NilError(t, err)
	assert.Assert(t, initResp.(*InitializeResponse).CurrentDirectory != "")
	const projectQuery = `{"snapshot":1,"project":1}`
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = borrowed.HandleRequest(canceled, string(MethodGetSemanticDiagnostics), []byte(projectQuery))
	assert.ErrorIs(t, err, context.Canceled)
	_, err = borrowed.HandleRequest(ctx, string(MethodGetSemanticDiagnostics), []byte(projectQuery))
	assert.NilError(t, err)
	_, err = borrowed.HandleRequest(ctx, string(MethodGetGlobalDiagnostics), []byte(projectQuery))
	assert.NilError(t, err)
	ast, err := borrowed.HandleRequest(ctx, string(MethodGetSourceFile), []byte(`{"snapshot":1,"project":1,"file":"`+path+`"}`))
	assert.NilError(t, err)
	data, ok := ast.(RawBinary)
	assert.Assert(t, ok && len(data) > 0)
	_, err = borrowed.HandleRequest(ctx, string(MethodUpdateSnapshot), []byte(`{}`))
	assert.ErrorContains(t, err, "borrowed program")
	_, err = borrowed.HandleRequest(ctx, string(MethodGetSourceFileNames), []byte(`{"snapshot":1,"project":2}`))
	assert.ErrorContains(t, err, "2")
}
