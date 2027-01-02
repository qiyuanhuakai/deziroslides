package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func init() {
	cli = append(cli, func(args []string) bool {
		if len(args) == 0 {
			return false
		}
		if args[0] != "run" {
			switch strings.ToLower(filepath.Ext(args[0])) {
			case ".mjs", ".cjs", ".js":
				exitDiagnostic(luaauthor.LanguageError(), slices.Contains(args, "--json"))
			}
			return false
		}
		if len(args) == 1 || slices.Contains(args, "--help") {
			showHelp([]string{"run", "--help"})
			return true
		}
		ctx, cancel := cliContext(slices.Contains(args, "--progress-json"))
		err := runCLI(ctx, args, os.Stdout, true)
		cancel()
		if err != nil {
			exitDiagnostic(err, slices.Contains(args, "--json"))
		}
		return true
	})
}

func readAuthorSource(path string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".lua") {
		return "", luaauthor.LanguageError()
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return "", contract.Error("invalid_input", "source", "local text file required")
	}
	src, err := io.ReadAll(io.LimitReader(f, luahost.MaxSource+1))
	if err != nil {
		return "", err
	}
	text := strings.TrimPrefix(string(src), "\ufeff")
	return text, luahost.Text(text)
}
func cliAuthorOptions(ctx context.Context, h store.Snapshot, f fileFlags) (compose.Options, error) {
	o := compose.Local()
	o.Exports = map[string]bool{}
	if grants := f["allow-package"]; grants != "" {
		for _, ref := range strings.Split(grants, ",") {
			if _, _, err := pkgmanager.Split(ref); err != nil {
				return o, err
			}
			o.Exports[ref] = f["allow-generator"] != ""
		}
	} else if f["allow-generator"] != "" {
		return o, contract.Error("scope_required", "allow-package", "specify the authorized package exports")
	}
	if table := f["datasets"]; table != "" {
		if h.Plan == nil {
			return o, contract.Error("missing_dataset", "datasets", "--datasets needs --input")
		}
		var err error
		o.Tables, err = compose.FromDocument(ctx, h.Doc, strings.Split(table, ","))
		if err != nil {
			return o, err
		}
	}
	if file := f["data"]; file != "" {
		var d batch.Data
		if err := readCLIData(file, batch.MaxBytes, &d); err != nil {
			return o, err
		}
		t, err := batch.New(ctx, d)
		if err != nil {
			return o, err
		}
		if o.Tables == nil {
			o.Tables = map[string]*batch.Table{}
		}
		if o.Tables[d.ID] != nil || h.Plan != nil && store.Find(h.Doc, "datasets", d.ID) != nil {
			return o, contract.Error("identity_conflict", d.ID, "choose a distinct external dataset ID")
		}
		o.Tables[d.ID] = t
	}
	return o, nil
}

func runCLI(ctx context.Context, args []string, w io.Writer, native bool) error {
	argv := slices.Clone(args)
	for i, v := range argv {
		if v == "-o" {
			argv[i] = "--out"
		}
	}
	f, pos, err := cliFlags(argv, "input= scene= binding-id= source-digest= params= seed= datasets= data= allow-package= allow-generator out= no-previews dry-run task= "+layoutFlags)
	invalid := func(msg string) error { return contract.Error("invalid_input", "run", msg) }
	if err != nil || len(pos) != 1 {
		return invalid("see dzs run --help")
	}
	script := pos[0]
	if !strings.EqualFold(filepath.Ext(script), ".lua") {
		return luaauthor.LanguageError()
	}
	source, dest, dry := f["input"], f["out"], f["dry-run"] != ""
	if dry == (dest != "") {
		return invalid("specify either -o NEW.dzs or --dry-run")
	}
	if f["data"] == "-" && f["params"] == "-" {
		return invalid("stdin must have a single role")
	}
	var before dzs.Fingerprint
	if !dry {
		if dzs.Kind(dest) != dzs.Presentation {
			return invalid("output must end in .dzs")
		}
		for _, path := range []string{script, source, f["params"], f["data"], f["task"]} {
			if path != "" && dzs.SamePath(path, dest) {
				return outputProblem("CONFLICT")
			}
		}
		before, err = dzs.Baseline(dest)
		if err != nil {
			return err
		}
		if before.Exists() {
			return outputProblem("CONFLICT")
		}
	}
	task, err := readFileTask(f)
	if err != nil {
		return err
	}
	if task.Mode != "direct" && !dry {
		return invalid("use --dry-run for non-direct tasks")
	}
	q := compose.Request{Scene: f["scene"], Binding: f["binding-id"], Digest: f["source-digest"]}
	if q.Source, err = readAuthorSource(script); err != nil {
		return err
	}
	if in := f["params"]; in != "" {
		if err = readCLIData(in, 1<<20, &q.Parameters); err != nil {
			return err
		}
	}
	if s := f["seed"]; s != "" {
		v, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return invalid("seed must be an unsigned 32-bit integer")
		}
		q.Seed = contract.Ptr(uint32(v))
	}
	var h store.Snapshot
	if source != "" {
		p, err := store.OpenProject(source, true)
		if err != nil {
			return err
		}
		if a := p.Origin.Container.Archive; a != nil {
			defer a.Close()
		}
		var st store.Store
		st.Adopt(p)
		h = st.Read()
	}
	opts, err := cliAuthorOptions(ctx, h, f)
	if err != nil {
		return err
	}
	c, err := compose.Run(ctx, h, q, opts)
	if err != nil {
		return err
	}
	plan, err := c.Preview(task)
	if err != nil {
		return err
	}
	if err = store.ValidateMedia(plan.Doc); err != nil {
		return err
	}
	result := O{"ok": true, "dryRun": dry, "written": false, "scenes": c.Reports, "metrics": c.Metrics, "revision": c.Head.Revision, "requires_review": c.Review}
	if err = checkLayout(ctx, plan, f, result); err != nil {
		return err
	}
	if h.Plan != nil {
		if err = h.Origin.CheckSource(ctx); err != nil {
			return err
		}
	}
	if c.Review {
		result["code"] = "requires_review"
		result["next_actions"] = []string{"review the generated changes in the editor"}
		if !dry {
			d := contract.Error("requires_review", q.Binding, "manual edits would be lost")
			d.Hint = "Run with --dry-run for the conflicting fields. No file was written."
			return d
		}
	} else if !dry {
		if err = saveAuthoredDZS(ctx, c.Head, plan, dest, before, source != "", f["no-previews"] == "", native); err != nil {
			return err
		}
		result["written"] = true
	}
	enc := json.NewEncoder(w)
	if f["json"] == "" {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(result)
}

func saveAuthoredDZS(ctx context.Context, head store.Snapshot, plan *store.Plan, dest string, before dzs.Fingerprint, verify, previews, native bool) error {
	// Saving a private store never swaps the input file or invokes Lua again.
	var st store.Store
	var err error
	st.Adopt(&store.Project{Origin: *head.Origin, Plan: plan})
	snap := st.Read()
	save := store.SaveOptions{Revision: snap.Revision, Expected: &before, Copy: true, VerifySource: verify}
	if previews {
		save.Previews, err = cliPreviews(ctx, plan, snap.Origin.Container, native)
		if err != nil && !errors.Is(err, errNoPreview) {
			return err
		}
	}
	if err = st.SaveProject(ctx, dest, save); err != nil {
		return err
	}

	if a := st.Read().Origin.Container.Archive; a != nil && a != head.Origin.Container.Archive {
		_ = a.Close()
	}
	return nil
}
