package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var fileCommands = map[string]string{
	"locate":  "scene= element= op= asset= entity= component= instance= relation= recording= visit= occurrence= control= route= beat= dataset= variable=",
	"inspect": "recordings parameters algorithms generators events=", "generate": "request= dry-run", "algorithm": "request= dry-run allow-generator", "validate": "full " + layoutFlags, "apply": "commands= mode= task= overwrite dry-run allow-generator allow-playback remove-playback " + layoutFlags, "unpack": "git", "pack": "overwrite no-previews storage=",
	"new": "template= example= language= overwrite no-previews", "template": "examples overwrite no-previews language= preflight",
	"extract": "scene= slide= elements= step= resolve= rebind= overwrite no-previews preflight",
	"convert": "overwrite no-previews git storage=", "thumbnail": "size=", "salvage": "replace= no-previews preflight",
}

func init() {
	cli = append(cli, func(args []string) bool {
		if len(args) == 0 {
			return false
		}
		if _, ok := fileCommands[args[0]]; !ok {
			return false
		}
		if err := filesCLI(args, true); err != nil {
			exitDiagnostic(err, slices.Contains(args, "--json"))
		}
		return true
	})
}

func exitDiagnostic(err error, structured bool) {
	if errors.Is(err, errLayoutReported) {
		os.Exit(1)
	}
	var diagnostic *contract.Diagnostic
	if errors.As(err, &diagnostic) {
		if structured {
			_ = json.NewEncoder(os.Stderr).Encode(diagnostic)
		} else {
			fmt.Fprintln(os.Stderr, safeConsole(diagnostic.Error()))
			if len(diagnostic.Chain) > 0 {
				fmt.Fprintln(os.Stderr, safeConsole(strings.Join(diagnostic.Chain, " -> ")))
			}
			if diagnostic.Hint != "" {
				fmt.Fprintln(os.Stderr, safeConsole(diagnostic.Hint))
			}
		}
		os.Exit(1)
	}
	p := store.FileError(err)
	if errors.Is(err, context.Canceled) {
		p.Code = "CANCELLED"
	}
	var cause *store.Problem
	if errors.As(err, &cause) {
		p.Index = cause.Index
	}
	if p.Code == "WRITE_FAILED" {
		// Renderer errors may have a public code but may also include file paths,
		// a command payload or operating system details. Never echo the latter.
		token := strings.Fields(err.Error())
		if len(token) > 0 && len(token[0]) < 64 && strings.Trim(token[0], "ABCDEFGHIJKLMNOPQRSTUVWXYZ_0123456789") == "" {
			p.Code = token[0]
		}
	}
	if structured {
		_ = json.NewEncoder(os.Stderr).Encode(p)
	} else {
		if p.Index != nil {
			fmt.Fprintf(os.Stderr, "command[%d]: ", *p.Index)
		}
		fmt.Fprintln(os.Stderr, p)
		if p.Code == "TEXT_RENDERER_UNAVAILABLE" {
			fmt.Fprintln(os.Stderr, "Check the system fonts and text renderer. Linux requires Pango, Cairo and an installed font.")
		}
		if p.Code == "BROWSER_UNAVAILABLE" {
			fmt.Fprintln(os.Stderr, "Install Chromium, Chrome or Edge, or set DZS_BROWSER to its executable path.")
		}
	}
	os.Exit(1)
}

type fileFlags map[string]string

func safeConsole(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 128 && r < 160 {
			return ' '
		}
		return r
	}, s)
}

func cliFlags(args []string, allowed string) (fileFlags, []string, error) {
	keys := strings.Fields(allowed + " json")
	opts := fileFlags{}
	var pos []string
	for i := 1; i < len(args); i++ {
		word := args[i]
		if word == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(word, "--") {
			pos = append(pos, word)
			continue
		}
		k, v, has := strings.Cut(strings.TrimPrefix(word, "--"), "=")
		if opts[k] != "" {
			return nil, nil, outputProblem("INVALID_ARGUMENT")
		}
		if slices.Contains(keys, k+"=") {
			if !has {
				i++
				if i >= len(args) {
					return nil, nil, outputProblem("INVALID_ARGUMENT")
				}
				v = args[i]
			}
			if v == "" || strings.HasPrefix(v, "--") {
				return nil, nil, outputProblem("INVALID_ARGUMENT")
			}
		} else if has || !slices.Contains(keys, k) {
			return nil, nil, outputProblem("INVALID_ARGUMENT")
		} else {
			v = "true"
		}
		opts[k] = v
	}
	return opts, pos, nil
}

func fileArgs(args []string) (fileFlags, []string, error) {
	if len(args) < 2 {
		return nil, nil, outputProblem("INVALID_ARGUMENT")
	}
	allowed, ok := fileCommands[args[0]]
	if !ok {
		return nil, nil, outputProblem("INVALID_COMMAND")
	}
	opts, pos, err := cliFlags(args, allowed)
	if err != nil {
		return nil, nil, err
	}
	want := 2
	if args[0] == "new" || args[0] == "inspect" || args[0] == "locate" || args[0] == "validate" || (opts["preflight"] != "" || opts["dry-run"] != "" || args[0] == "apply" && (opts["mode"] != "" || opts["task"] != "")) && len(pos) == 1 {
		want = 1
	}
	if len(pos) != want {
		return nil, nil, outputProblem("INVALID_ARGUMENT")
	}
	return opts, pos, nil
}

func filesCLI(args []string, native bool) error {
	flags, pos, e := fileArgs(args)
	if e != nil {
		return e
	}
	op := args[0]
	src := pos[0]
	dst := ""
	if len(pos) > 1 {
		dst = pos[1]
	}
	if op == "new" {
		if flags["template"] != "" && (flags["example"] != "" || flags["language"] != "") || flags["example"] == "" && flags["language"] != "" {
			return outputProblem("INVALID_ARGUMENT")
		}
		src, dst = flags["template"], pos[0]
	}
	emit := func(x any) error { return json.NewEncoder(os.Stdout).Encode(x) }
	result := func(x any) error {
		if flags["json"] != "" {
			return emit(x)
		}
		return nil
	}
	ctx, cancel := cliContext(flags["progress-json"] != "")
	defer cancel()
	if op == "thumbnail" {
		size := 256
		if flags["size"] != "" {
			size, e = strconv.Atoi(flags["size"])
			if e != nil || size < 1 || size > 1280 {
				return outputProblem("INVALID_SIZE")
			}
		}
		return thumbnailFile(src, dst, size)
	}
	gitSource := flags["git"] != ""
	storage := flags["storage"]
	if storage != "" && (storage != "legacy" && storage != "compact" || gitSource || dzs.Kind(dst) == "") {
		return outputProblem("INVALID_ARGUMENT")
	}
	repack := op == "convert" && storage != "" && dzs.Kind(src) != ""
	if repack && dzs.Kind(src) != dzs.Kind(dst) {
		return outputProblem("KIND_MISMATCH")
	}
	if op == "inspect" && (flags["recordings"] != "" || flags["parameters"] != "" || flags["algorithms"] != "" || flags["generators"] != "" || flags["events"] != "") {
		project, e := store.OpenProject(src, false)
		if e != nil {
			return e
		}
		if a := project.Origin.Container.Archive; a != nil {
			defer a.Close()
		}
		report := O{}
		if flags["recordings"] != "" {
			report["recordings"] = store.RecordingSummaries(project.Doc)
		}
		if flags["generators"] != "" {
			report["generators"] = store.GeneratorSummaries(project.Doc)
			index, idxErr := pkgmanager.User().List()
			report["authoring"] = compose.Describe(project.Doc, "", &index)
			if idxErr != nil {
				report["package_error"] = contract.Code(idxErr)
			}
		}
		if flags["algorithms"] != "" {
			report["algorithms"] = store.Algorithms(project.Doc)
		}
		if id := flags["events"]; id != "" {
			sc := store.Find(project.Doc, "scenes", id)
			if sc == nil {
				return contract.Error("missing_scene", id, "unknown presentation scene")
			}
			data, err := store.RecordedEvents(ctx, sc)
			if err != nil {
				return err
			}
			report["events"] = data
		}
		if flags["parameters"] != "" {
			report["components"] = store.ComponentParameters(project.Doc, "", "")
		}
		return emit(report)
	}
	if op == "inspect" || op == "unpack" || (op == "convert" && gitSource && dzs.Kind(src) != "") {
		a, e := dzs.Open(src)
		if e != nil {
			return e
		}
		defer a.Close()
		if op == "inspect" {
			return emit(a.Info(src))
		}
		if e = a.CheckKind(src); e != nil {
			return e
		}
		if gitSource {
			if op == "unpack" {
				if err := os.MkdirAll(dst, 0700); err != nil {
					return err
				}
				info, err := os.Lstat(dst)
				if err != nil || !info.IsDir() {
					return outputProblem("UNSAFE_PATH")
				}
				entries, err := os.ReadDir(dst)
				if err != nil || len(entries) != 0 {
					return outputProblem("CONFLICT")
				}
				dst = filepath.Join(dst, dzs.GitEntry)
			}
			if err := a.ExportGit(ctx, dst); err != nil {
				return err
			}
			return result(O{"ok": true, "kind": a.Meta["kind"], "documentId": a.Meta["documentId"], "sourceFormat": dzs.GitFormat, "entry": dst})
		}
		if e = a.Unpack(ctx, dst); e != nil {
			return e
		}
		return result(O{"ok": true, "kind": a.Meta["kind"], "documentId": a.Meta["documentId"]})
	}
	t := dzs.Transaction{Path: dst, Overwrite: flags["overwrite"] != "", Protect: []string{src}}
	var d O
	var file dzs.Package
	var bundle *store.Bundle
	var rescue *store.Rescue
	var candidateInfo O
	if op == "new" && flags["template"] == "" && flags["example"] == "" {
		t.Protect = nil
		d = store.NewPresentation()
		file = dzs.New(dzs.Presentation)
	} else if op == "new" && flags["example"] != "" {
		t.Protect = nil
		d, e = store.NewExample(flags["example"], flags["language"], "")
		if e != nil {
			return e
		}
		file = dzs.New(dzs.Presentation)
	} else if op == "salvage" {
		replacements := map[string]O{}
		if spec := flags["replace"]; spec != "" {
			var names map[string]string
			if json.Unmarshal([]byte(spec), &names) != nil {
				return outputProblem("INVALID_ARGUMENT")
			}
			for id, name := range names {
				asset, err := replacementAsset(name)
				if err != nil {
					return err
				}
				replacements[id] = asset
			}
		}
		rescue, e = store.Salvage(ctx, src, replacements)
		if rescue != nil && flags["preflight"] != "" {
			return emit(rescue)
		}
		if e != nil {
			return e
		}
		d, file = rescue.Project.Doc, rescue.Project.Origin.Container
	} else if op == "pack" {
		entry := filepath.Join(src, dzs.GitEntry)
		if info, err := os.Lstat(entry); err == nil {
			parent, err := os.Lstat(src)
			if err != nil || !parent.IsDir() || !info.Mode().IsRegular() {
				return outputProblem("UNSAFE_PATH")
			}
			project, err := store.OpenProject(entry, true)
			if err != nil {
				return err
			}
			if !project.Origin.GitSource {
				return outputProblem("KIND_MISMATCH")
			}
			d, file = project.Doc, project.Origin.Container
		} else {
			d, file, e = dzs.ReadTree(src)
		}
		if e != nil {
			return e
		}
		if rel, err := filepath.Rel(src, dst); err == nil && filepath.IsLocal(rel) {
			return outputProblem("UNSAFE_PATH")
		}
	} else {
		var p *store.Project
		if repack {
			p, e = store.OpenForExport(src)
		} else {
			p, e = store.OpenProject(src, true)
		}
		if e != nil {
			return e
		}
		if a := p.Origin.Container.Archive; a != nil {
			defer a.Close()
		}
		d = p.Doc
		switch op {
		case "algorithm", "generate":
			if flags["request"] == "" || flags["dry-run"] != "" && dst != "" {
				return outputProblem("INVALID_ARGUMENT")
			}
			f, err := os.Open(flags["request"])
			if err != nil {
				return err
			}
			raw, err := io.ReadAll(io.LimitReader(f, 2<<20+1))
			f.Close()
			var cmd O
			if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, &cmd) != nil || cmd == nil {
				return outputProblem("INVALID_ARGUMENT")
			}
			preview := store.PreviewAlgorithm
			if op == "generate" {
				preview = store.PreviewGenerator
			} else {
				cmd, err = compose.Algorithm(ctx, p.Doc, cmd, compose.Local(), flags["allow-generator"] != "")
				if err != nil {
					return err
				}
			}
			candidate, info, err := preview(p.Plan, cmd)
			if err != nil {
				return err
			}
			if flags["dry-run"] != "" {
				return emit(info)
			}
			candidateInfo = info
			d = candidate.Doc
			file = p.Origin.Container
			if file.Kind == "" {
				file = dzs.New(dzs.Presentation)
			}
			t.Protect = append(t.Protect, flags["request"])
		case "locate":
			info, err := locateSource(p, flags)
			if err != nil {
				return err
			}
			return emit(info)
		case "apply":
			return applyBatch(ctx, p, src, dst, flags)
		case "validate":
			r := O{"ok": true, "scope": "full", "kind": p.Origin.Kind(), "pageCount": len(p.Book.Pages), "assets": len(store.List(d["assets"]))}
			if len(p.Book.Warnings) > 0 {
				safe := make([]*store.Problem, 0, len(p.Book.Warnings))
				for i := range p.Book.Warnings {
					safe = append(safe, store.FileError(&p.Book.Warnings[i]))
				}
				r["warnings"] = safe
			}
			if err := checkLayout(ctx, p.Plan, flags, r); err != nil {
				return err
			}
			if r["scope"] == "visual" || r["scope"] == "layout" || r["warnings"] != nil {
				return emit(r)
			}
			return result(r)
		case "convert":
			if repack {
				file = p.Origin.Container
				if file.Archive == nil {
					return outputProblem("KIND_MISMATCH")
				}
				if flags["no-previews"] == "" {
					file.Previews = map[string][]byte{}
					for name := range file.Archive.Files {
						if strings.HasPrefix(name, "previews/") {
							if e = ctx.Err(); e != nil {
								return e
							}
							buf, err := file.Archive.Bytes(name)
							if err != nil {
								return err
							}
							file.Previews[name] = buf
						}
					}
				}
			} else if p.Origin.Legacy || p.Origin.GitSource {
				file = p.Origin.Container
				if file.Kind == "" {
					file, e = dzs.FromJSON(d, p.Origin.V1)
					if e != nil {
						return e
					}
				}
			} else {
				file = p.Origin.Container
				if flags["no-previews"] != "" {
					file = file.WithoutPreviewCache()
				}
				if e = store.ExportJSON(ctx, t, d, file); e != nil {
					return e
				}
				return result(O{"ok": true, "documentVersion": file.JSONVersion(), "format": "JSON"})
			}
		case "new":
			instance, err := p.Instance()
			if err != nil {
				return err
			}
			d = instance.Doc
			file = instance.Origin.Container
		case "extract":
			sel := store.Selection{SceneID: flags["scene"], SlideID: flags["slide"], Resolve: flags["resolve"]}
			if (sel.SceneID == "") == (sel.SlideID == "") || !slices.Contains([]string{"", "detach", "expand"}, sel.Resolve) {
				return outputProblem("INVALID_ARGUMENT")
			}
			if flags["elements"] != "" {
				sel.IDs = strings.Split(flags["elements"], ",")
			}
			if flags["step"] != "" {
				sel.Step, e = strconv.Atoi(flags["step"])
				if e != nil || sel.Step < 0 {
					return outputProblem("INVALID_ARGUMENT")
				}
			}
			if flags["rebind"] != "" && json.Unmarshal([]byte(flags["rebind"]), &sel.Rebind) != nil {
				return outputProblem("INVALID_ARGUMENT")
			}
			bundle, e = store.Extract(p.Plan, sel)
			if e != nil {
				return e
			}
		case "template":
			if !slices.Contains([]string{"", "en", "zh"}, flags["language"]) {
				return outputProblem("INVALID_ARGUMENT")
			}
			bundle, e = store.MakeTemplate(p.Plan, flags["examples"] != "", flags["language"])
			if e != nil {
				return e
			}
		default:
			return outputProblem("INVALID_COMMAND")
		}
	}
	if bundle != nil {
		if flags["preflight"] != "" {
			return emit(bundle.Review)
		}
		if e = bundle.Ready(); e != nil {
			return e
		}
		d, file = bundle.Doc, bundle.File
	}
	if dzs.Kind(dst) != file.Kind {
		return dzs.Fail("KIND_MISMATCH", "/destination", file.Kind, dzs.Ext(file.Kind))
	}
	if dzs.SamePath(src, dst) {
		return outputProblem("CONFLICT")
	}
	before, e := dzs.Baseline(dst)
	if e != nil {
		return e
	}
	if before.Exists() && !t.Overwrite {
		return outputProblem("CONFLICT")
	}
	t.Expected = &before
	file.LegacyStorage = storage == "legacy"
	if flags["no-previews"] != "" {
		file.Previews = nil
	}
	if flags["no-previews"] == "" && !repack && !(op == "convert" && file.UnchangedJSON()) {
		plan, e := store.Compile(d)
		if e != nil {
			return e
		}
		if e = store.ValidateReferences(plan); e != nil {
			return e
		}
		if e = store.ValidateMedia(d); e != nil {
			return e
		}
		file.Previews, e = cliPreviews(ctx, plan, file, native)
		if e != nil && !errors.Is(e, errNoPreview) {
			return e
		}
	}
	if e = store.WriteProject(ctx, t, d, file); e != nil {
		return e
	}
	if candidateInfo != nil {
		return emit(candidateInfo)
	}
	if rescue != nil {
		return emit(rescue)
	}
	return result(O{"ok": true, "kind": file.Kind, "documentId": file.ID, "pageCount": len(store.List(d["slides"])), "previews": len(file.Previews), "hasCover": len(file.Previews[dzs.Cover]) > 0})
}

func thumbnailFile(src, dst string, size int) error {
	data, e := systemThumbnail(src, size)
	if e != nil {
		return e
	}
	if dst == "-" {
		_, e = os.Stdout.Write(data)
		return e
	}
	// Thumbnail managers may provide a pre-created *empty* file.
	st, e := os.Lstat(dst)
	if e == nil && (!st.Mode().IsRegular() || st.Size() != 0) {
		return outputProblem("CONFLICT")
	}
	return (dzs.Transaction{Path: dst, Overwrite: e == nil, Protect: []string{src}, Write: func(w io.Writer) error { _, e := w.Write(data); return e }, Validate: func(*os.File) error { return nil }}).Run(context.Background())
}

func replacementAsset(name string) (O, error) {
	typ := imageType(name)
	if strings.EqualFold(filepath.Ext(name), ".mp4") {
		typ = "video/mp4"
	}
	if typ == "" {
		return nil, outputProblem("UNSUPPORTED_MEDIA")
	}
	return store.ResourceFile(name, typ)
}
