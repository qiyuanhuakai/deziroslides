package dzs

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) {
	cause := syscall.ENOSPC
	if runtime.GOOS == "windows" {
		cause = syscall.Errno(112) // ERROR_DISK_FULL
	}
	return 0, &os.PathError{Op: "write", Path: "private destination", Err: cause}
}

func TestFullDiskDiagnostic(t *testing.T) {
	err := New(Presentation).Write(t.Context(), fullDisk{}, sample())
	var prob *Error
	if !errors.As(err, &prob) || prob.Code != "WRITE_FAILED" || prob.Path != "/output/space" || err.Error() != "WRITE_FAILED /output/space" {
		t.Fatal(err)
	}
}

func TestInterruptedPublication(t *testing.T) {
	if destination := os.Getenv("DZS_CRASH_TEST_TARGET"); destination != "" {
		err := (Transaction{Path: destination, Overwrite: true, Write: func(w io.Writer) error {
			if _, e := w.Write([]byte("partial ZIP")); e != nil {
				return e
			}
			// Simulate a killed process during a write, before a defer can run.
			os.Exit(97)
			return nil
		}}).Run(t.Context())
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "原件.dzs")
	original := makeZIP(t, New(Presentation), sample())
	if e := os.WriteFile(file, original, 0600); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestInterruptedPublication$")
	cmd.Env = append(os.Environ(), "DZS_CRASH_TEST_TARGET="+file)
	if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != 97 {
		t.Fatal(err)
	}
	verify := func() {
		t.Helper()
		got, e := os.ReadFile(file)
		if e != nil || !bytes.Equal(got, original) {
			t.Fatal("partial result", e)
		}
		if e := openZip(t, got).Verify(); e != nil {
			t.Fatal(e)
		}
	}
	verify()
	for _, phase := range []string{"partial write", "validation", "locked target", "modified temp", "alias"} {
		t.Run(phase, func(t *testing.T) {
			seed := New(Presentation)
			tx := Transaction{Path: file, Overwrite: true, Write: func(w io.Writer) error { return seed.Write(t.Context(), w, sample()) }}
			want := "CONFLICT"
			switch phase {
			case "partial write":
				tx.Write = func(w io.Writer) error {
					if _, err := w.Write([]byte("partial")); err != nil {
						return err
					}
					return errors.New("no space left on device")
				}
				want = "WRITE_FAILED"
			case "validation":
				tx.Validate = func(f *os.File) error { return badDigest(Manifest) }
				want = "BAD_DIGEST"
			case "locked target":
				lock, e := openSource(file)
				if e != nil {
					t.Fatal(e)
				}
				defer lock.Close()
				if !lockExisting(lock) {
					t.Fatal("lock failed")
				}
			case "modified temp":
				var temp string
				tx.Validate = func(f *os.File) error { temp = f.Name(); return nil }
				tx.Commit = func(swap func() (Fingerprint, error)) error {
					if err := os.WriteFile(temp, []byte("changed"), 0600); err != nil {
						t.Fatal(err)
					}
					_, e := swap()
					return e
				}
			case "alias":
				other := filepath.Join(dir, "alias.dzs")
				if e := os.Link(file, other); e != nil {
					t.Skip(e)
				}
				tx.Protect = []string{other}
			}
			if e := tx.Run(t.Context()); !Is(e, want) {
				t.Fatal(phase, e)
			} else if phase == "locked target" && e.Error() != "CONFLICT /file/busy" {
				t.Fatal("lost busy-file status", e)
			}
			verify()
		})
	}
}
func TestLongUnicodePath(t *testing.T) {
	dir := t.TempDir()
	for len(dir) < 340 {
		dir = filepath.Join(dir, "中文 文稿文件夹")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	name := filepath.Join(dir, "示例 有空格.dzs")
	p := New(Presentation)
	tx := Transaction{Path: name, Write: func(w io.Writer) error { return p.Write(t.Context(), w, sample()) }}
	if err := tx.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	a, e := Open(name)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if e = a.Verify(); e != nil {
		t.Fatal(e)
	}
	tx.Overwrite = true
	if e = tx.Run(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e = a.Verify(); e != nil {
		t.Fatal("old handle not valid", e)
	}
}

func TestTreeHardLinksAndReplacement(t *testing.T) {
	data := sample()
	sum := Sum([]byte("before"))
	data["assets"] = []any{
		Object{"id": "one", "digest": sum, "data": "YmVmb3Jl"},
		Object{"id": "two", "digest": "sha256:" + sum, "data": "YmVmb3Jl"}}
	doc := openZip(t, makeZIP(t, New(Presentation), data))
	folder := t.TempDir()
	if err := doc.Unpack(t.Context(), folder); err != nil {
		t.Fatal(err)
	}
	if err := doc.Unpack(t.Context(), folder); !Is(err, "CONFLICT") {
		t.Fatal(err)
	}
	path := filepath.Join(folder, mediaPath(sum))
	if e := os.WriteFile(path, []byte("after"), 0600); e != nil {
		t.Fatal(e)
	}
	d, p, e := ReadTree(folder)
	if e != nil {
		t.Fatal(e)
	}
	packed := openZip(t, makeZIP(t, p, d))
	if e = packed.Verify(); e != nil {
		t.Fatal(e)
	}
	fresh := mediaPath(Sum([]byte("after")))
	if packed.Files[mediaPath(sum)] != nil || packed.Files[fresh] == nil {
		t.Fatal("stale digest")
	}
	for _, r := range array(packed.Index["assets"]) {
		if obj(r)["path"] != fresh {
			t.Fatal("stale reference")
		}
	}
	ext := filepath.Join(t.TempDir(), "outside.bin")
	if e = os.Link(path, ext); e != nil {
		t.Skip(e)
	}
	if _, _, e = ReadTree(folder); !Is(e, "UNSAFE_PATH") {
		t.Fatal("hardlink accepted", e)
	}
	if e = os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(ext, path); e == nil {
		if _, _, e = ReadTree(folder); !Is(e, "UNSAFE_PATH") {
			t.Fatal("symlink accepted", e)
		}
	}
}
