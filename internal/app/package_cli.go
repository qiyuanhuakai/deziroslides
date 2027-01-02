package app

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
	"github.com/qiyuanhuakai/deziroslides/luaext"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func init() {
	cli = append(cli, func(a []string) bool {
		if len(a) == 0 || a[0] != "package" {
			return false
		}
		if len(a) == 1 || slices.Contains(a, "--help") {
			showHelp([]string{"package", "--help"})
			return true
		}
		ctx, cancel := cliContext(false)
		err := packageCLI(ctx, a[1:], os.Stdout)
		cancel()
		if err != nil {
			exitDiagnostic(err, slices.Contains(a, "--json"))
		}
		return true
	})
}

func packageCLI(ctx context.Context, args []string, w io.Writer) error {
	invalid := func(msg string) error { return contract.Error("invalid_input", "package", msg) }
	if len(args) == 0 {
		return invalid("missing action")
	}
	action := args[0]
	allowed, ok := map[string]string{
		"pack": "out=", "verify": "", "install": "catalog=", "list": "", "remove": "", "clean": "",
		"inspect": "guide playback", "search": "kind= input= capability= versions limit=",
		"build":   "input= table= out= allow-generator allow-playback no-previews sample",
		"extract": "scene= component= out= dry-run static allow-generator",
	}[action]
	if !ok {
		return invalid("unknown action")
	}
	flags, pos, err := cliFlags(args, allowed)
	if err != nil {
		return invalid("invalid flags, see dzs package --help")
	}
	if len(pos) > 1 || action != "search" && ((action == "list" || action == "clean") != (len(pos) == 0)) {
		return invalid("wrong argument count")
	}
	var val string
	if len(pos) == 1 {
		val = pos[0]
	}
	enc := json.NewEncoder(w)
	if flags["json"] == "" {
		enc.SetIndent("", "  ")
	}
	write := func(data any, err error) error {
		if err != nil {
			return err
		}
		return enc.Encode(data)
	}
	m := pkgmanager.User()
	switch action {
	case "extract":
		return extractCLI(ctx, val, flags, enc)
	case "pack":
		if !strings.EqualFold(filepath.Ext(flags["out"]), ".dzsp") {
			return invalid("--out FILE.dzsp required")
		}
		st, err := os.Lstat(val)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return invalid("expected a local package directory")
		}
		root, err := os.OpenRoot(val)
		if err != nil {
			return err
		}
		defer root.Close()
		b, err := dzsp.PackFS(ctx, root.FS())
		if err != nil {
			return err
		}
		r, err := m.Verify(ctx, b)
		if err != nil {
			return err
		}
		if err = writePackageResult(ctx, flags["out"], b); err != nil {
			return err
		}
		return enc.Encode(r)
	case "verify", "install":
		b, err := pkgmanager.ReadFile(val)
		if err != nil {
			return err
		}
		if action == "verify" {
			return write(m.Verify(ctx, b))
		}
		if path := flags["catalog"]; path != "" {
			var c pkgmanager.Signed
			if err := readCLIData(path, 8<<20, &c); err != nil {
				return err
			}
			return write(m.InstallSigned(ctx, b, c, updates.PublicKey(), 1))
		}
		return write(m.Install(ctx, b))
	case "remove":
		return write(m.Remove(ctx, val))
	case "clean":
		return write(O{"cleaned": true}, m.Clean(ctx))
	case "list":
		return write(m.List())
	case "inspect":
		if flags["playback"] != "" {
			if flags["guide"] != "" {
				return invalid("request either --guide or --playback")
			}
			return write(m.PlaybackFiles(ctx, val))
		}
		return write(m.Inspect(ctx, val, flags["guide"] != ""))
	case "search":
		limit := 50
		if flags["limit"] != "" {
			limit, err = strconv.Atoi(flags["limit"])
			if err != nil || limit < 1 || limit > 100 {
				return invalid("limit must be between 1 and 100")
			}
		}
		return write(m.Search(ctx, pkgmanager.Filter{Query: val, Kind: flags["kind"], Input: flags["input"], Capability: flags["capability"], Versions: flags["versions"] != "", Limit: limit}))
	case "build":
		deck := strings.EqualFold(filepath.Ext(flags["out"]), ".dzs")
		if flags["allow-playback"] != "" && !deck {
			return invalid("--allow-playback requires an editable .dzs output")
		}
		if !deck && (!strings.EqualFold(filepath.Ext(flags["out"]), ".json") || flags["no-previews"] != "") {
			return invalid("use --out FILE.json or --out FILE.dzs [--no-previews]")
		}
		pkg, id, err := pkgmanager.Split(val)
		if err != nil {
			return err
		}
		in := core.Object{}
		if flags["sample"] != "" {
			if flags["input"] != "" || flags["table"] != "" {
				return invalid("use --sample or explicit input")
			}
			session, err := m.Open(ctx, pkg, nil, dzsp.DataOnly())
			if err != nil {
				return err
			}
			pkg = session.Record.Package.ID + "@" + session.Record.Package.Version
			val = pkg + "/" + id
			in, err = session.Package.Sample(id)
			session.Close()
			if err != nil {
				return err
			}
		}
		if path := flags["input"]; path != "" {
			if err = readCLIData(path, 6<<20, &in); err != nil {
				return err
			}
			if in == nil {
				return invalid("expected object")
			}
		}
		if opt := flags["table"]; opt != "" {
			field, path, ok := strings.Cut(opt, "=")
			if _, exists := in[field]; !ok || exists || field == "" || path == "" {
				return invalid("use --table FIELD=FILE with an unassigned field")
			}
			session, err := m.Open(ctx, pkg, nil, dzsp.AllowExtensions())
			if err != nil {
				return err
			}
			desc, err := session.Package.Describe(id)
			session.Close()
			if err != nil {
				return err
			}
			spec, ok := desc.Input.Properties[field]
			if !ok {
				return invalid("unknown table parameter")
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return invalid("expected a local table file")
			}
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			rows, err := batch.ReadRecords(ctx, file, filepath.Ext(path), spec)
			file.Close()
			if err != nil {
				return err
			}
			in[field] = rows
			// Resolve an unversioned name only once, including its schema.
			pkg = desc.Package.ID + "@" + desc.Package.Version
			val = pkg + "/" + id
		}
		if deck {
			dest := flags["out"]
			before, err := dzs.Baseline(dest)
			if err != nil {
				return err
			}
			if before.Exists() || flags["input"] != "" && dzs.SamePath(flags["input"], dest) {
				return outputProblem("CONFLICT")
			}
			o := compose.Local()
			if flags["allow-playback"] != "" {
				o.Playback = compose.IncludePlayback
			}
			candidate, err := compose.PackageDocument(ctx, val, in, o, flags["allow-generator"] != "")
			if err != nil {
				return err
			}
			plan, err := candidate.Preview(store.Task{})
			if err != nil {
				return err
			}
			if err = store.ValidateMedia(plan.Doc); err != nil {
				return err
			}
			if err = saveAuthoredDZS(ctx, candidate.Head, plan, dest, before, false, flags["no-previews"] == "", true); err != nil {
				return err
			}
			return enc.Encode(O{"format": "dzs", "scenes": candidate.Reports, "stops": len(plan.Book.Scenes["lesson"].Steps), "written": true})
		}
		s, err := m.Open(ctx, pkg, nil, dzsp.AllowExtensions())
		if err != nil {
			return err
		}
		defer s.Close()
		var executor dzsp.Executor
		if flags["allow-generator"] != "" {
			session := luaext.New(ctx, luahost.Process, luahost.Limits{})
			defer session.Close()
			executor = session
		}
		desc, err := s.Package.Describe(id)
		if err != nil {
			return err
		}
		if desc.Output == "records.v1" {
			records, err := s.Convert(ctx, id, in, "cli", executor)
			if err != nil {
				return err
			}
			b, err := json.Marshal(records)
			if err != nil {
				return err
			}
			if err = writePackageResult(ctx, flags["out"], b); err != nil {
				return err
			}
			return enc.Encode(O{"format": desc.Output, "source": desc.Locked(), "bytes": len(b)})
		}
		scene, err := s.Build(ctx, id, in, "cli", executor)
		if err != nil {
			return err
		}
		b, err := scene.Bytes()
		if err != nil {
			return err
		}
		if err = writePackageResult(ctx, flags["out"], b); err != nil {
			return err
		}
		return enc.Encode(O{"format": scene.Format, "source": scene.Source, "events": len(scene.Events), "stops": len(scene.Stops), "bytes": len(b)})
	}
	return invalid("unknown action")
}
func readCLIData(name string, limit int, out any) error {
	var r io.Reader = os.Stdin
	if name != "-" {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			return contract.Error("invalid_input", "file", "expected ordinary file")
		}
		r = f
	}
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return err
	}
	return contract.Decode(b, out, limit)
}
func writePackageResult(ctx context.Context, path string, b []byte) error {
	t := dzs.Transaction{Path: path, Write: func(w io.Writer) error { _, err := w.Write(b); return err }}
	return t.Run(ctx)
}
