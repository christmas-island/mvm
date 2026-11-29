package stdmod

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/mvm-sh/mvm/stdlib"
)

// Every file of the embedded archive is listed, has the size its index says,
// and reads back as a direct decompression does.
func TestDefaultFSMatchesArchive(t *testing.T) {
	if mp, ver := Resolve(); mp != ModulePath || ver != Version {
		t.Skip("MVMSTD is set")
	}
	z := stdlib.EmbeddedStd()
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	fsys := DefaultRemoteFS()
	want := map[string]string{}
	for _, zf := range zr.File {
		rel, ok := strings.CutPrefix(zf.Name, ModulePath+"@"+Version+"/")
		if !ok || strings.HasSuffix(rel, "/") {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		want[ModulePath+"/"+rel] = string(data)
	}
	seen := 0
	err = fs.WalkDir(fsys, ModulePath, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		seen++
		st, err := fs.Stat(fsys, p)
		if err != nil {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if w, ok := want[p]; !ok || string(data) != w || st.Size() != int64(len(w)) {
			t.Errorf("%s: in archive %v, stat size %d, read %d bytes, want %d", p, ok, st.Size(), len(data), len(w))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen != len(want) || seen == 0 {
		t.Errorf("listed %d files, want %d", seen, len(want))
	}
}
