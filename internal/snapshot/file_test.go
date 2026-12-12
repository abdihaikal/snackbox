// internal/snapshot/file_test.go
package snapshot_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/abdihaikal/snackbox/internal/snapshot"
)

func TestLoadSaveAndCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	f := snapshot.File[int]{Path: path}
	v, err := f.Load(1)
	if err != nil || v != 1 {
		t.Fatal(v, err)
	}
	if err = f.Save(2); err != nil {
		t.Fatal(err)
	}
	v, err = f.Load(0)
	if err != nil || v != 2 {
		t.Fatal(v, err)
	}
	if err = os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = f.Load(0); err == nil {
		t.Fatal("corrupt file accepted")
	}
}
