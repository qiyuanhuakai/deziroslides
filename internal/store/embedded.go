package store

import (
	"bytes"
	"strings"

	"github.com/google/uuid"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

// EmbeddedProject validates a package member in memory. It never assigns
// the package's file path as the save destination of an instantiated deck.
func EmbeddedProject(b []byte, kind string) (*Project, error) {
	a, err := dzs.OpenReader(bytes.NewReader(b), int64(len(b)), dzs.Desktop())
	if err != nil {
		return nil, err
	}
	defer a.Close()
	if err := a.ReadIndex(); err != nil {
		return nil, err
	}
	container := a.Package()
	if container.Kind != kind {
		return nil, issue("KIND_MISMATCH", "/kind")
	}
	plan, err := compileRecords(a, true, nil, false)
	if err != nil {
		return nil, err
	}
	// All records have been materialized. The library can now be uninstalled.
	container.Extensions = map[string][]byte{}
	for name := range a.Files {
		if !strings.HasPrefix(name, "extensions/") {
			continue
		}
		b, err := a.Bytes(name)
		if err != nil {
			return nil, err
		}
		container.Extensions[name] = b
	}
	container.Archive = nil
	container.ID = uuid.NewString()
	project := &Project{plan, Origin{Container: container}}
	if kind == dzs.Template {
		return project.Instance()
	}
	return project, nil
}

// ExampleProject uses a frozen package version chosen by the caller. The
// exported sample has no disk origin and is subject to normal media checks.
func ExampleProject(v any, format string) (*Project, error) {
	var doc O
	var err error
	switch format {
	case "dzs.example.v1":
		doc, err = instantiateExample(v, "")
	case "dzs.document.v1":
		doc, err = Migrate(Obj(v))
	default:
		return nil, issue("KIND_MISMATCH", "/format", format)
	}
	if err != nil {
		return nil, err
	}
	if err = ValidateMedia(doc); err != nil {
		return nil, err
	}
	p, err := Compile(doc)
	if err != nil {
		return nil, err
	}
	if err = ValidateReferences(p); err != nil {
		return nil, err
	}
	return &Project{Plan: p}, nil
}
