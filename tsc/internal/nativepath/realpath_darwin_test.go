package nativepath

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func TestRealpathHardlinkedFile(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	realPath := filepath.Join(tmp, "real.d.ts")
	alias := filepath.Join(tmp, "alias.d.ts")
	assert.NilError(t, os.WriteFile(realPath, []byte("export * from './lib';\n"), 0o666))
	assert.NilError(t, os.Link(realPath, alias))

	want, err := filepath.EvalSymlinks(alias)
	assert.NilError(t, err)

	stop := make(chan struct{})
	done := make(chan struct{})
	workerErr := make(chan error, 1)
	go func() {
		defer close(done)
		defer close(workerErr)
		for {
			select {
			case <-stop:
				return
			default:
				f, openErr := os.Open(realPath)
				if openErr == nil {
					openErr = f.Close()
				}
				if openErr != nil {
					workerErr <- openErr
					return
				}
			}
		}
	}()

	stopped := false
	stopWorker := func() {
		if !stopped {
			close(stop)
			<-done
			stopped = true
		}
	}
	defer stopWorker()

	for range 200 {
		got, err := Realpath(alias)
		assert.NilError(t, err)
		assert.Equal(t, got, want)
	}

	stopWorker()
	for err := range workerErr {
		assert.NilError(t, err)
	}
}

func TestRealpathDarwinPathsAndSymlinks(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	realDir := filepath.Join(tmp, "RealDir")
	assert.NilError(t, os.MkdirAll(realDir, 0o755))
	realFile := filepath.Join(realDir, "Sample.ts")
	assert.NilError(t, os.WriteFile(realFile, []byte("export {};\n"), 0o666))

	linkDir := filepath.Join(tmp, "LinkDir")
	assert.NilError(t, os.Symlink(realDir, linkDir))
	linkFile := filepath.Join(tmp, "LinkFile.ts")
	assert.NilError(t, os.Symlink(realFile, linkFile))

	wantDir, err := filepath.EvalSymlinks(realDir)
	assert.NilError(t, err)
	wantFile, err := filepath.EvalSymlinks(realFile)
	assert.NilError(t, err)

	gotDir, err := Realpath(realDir)
	assert.NilError(t, err)
	assert.Equal(t, gotDir, wantDir)

	gotFile, err := Realpath(realFile)
	assert.NilError(t, err)
	assert.Equal(t, gotFile, wantFile)

	gotViaLinkDir, err := Realpath(filepath.Join(linkDir, "Sample.ts"))
	assert.NilError(t, err)
	assert.Equal(t, gotViaLinkDir, wantFile)

	gotLinkFile, err := Realpath(linkFile)
	assert.NilError(t, err)
	assert.Equal(t, gotLinkFile, wantFile)

	gotDotDot, err := Realpath(filepath.Join(linkDir, "..", "RealDir", "Sample.ts"))
	assert.NilError(t, err)
	assert.Equal(t, gotDotDot, wantFile)

	_, err = Realpath(filepath.Join(tmp, "missing-file.ts"))
	assert.Assert(t, os.IsNotExist(err))
}
