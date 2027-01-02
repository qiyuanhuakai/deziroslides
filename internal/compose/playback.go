package compose

import (
	"fmt"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The default is portable creation, preserving an existing reviewed control
// only on an identical rebuild. Explicit removal does not change the scene.
type PlaybackChoice uint8

const (
	KeepPlayback PlaybackChoice = iota
	IncludePlayback
	RemovePlayback
)

func HasPlayback(scene O, instance string) bool {
	return slices.ContainsFunc(store.List(scene[reactive.Field]), func(v any) bool { return programOwner(v) == instance })
}
func programOwner(item any) string {
	return store.Str(store.Obj(store.Obj(item)["handler"])["instance"])
}

func (x *builder) playbackGrant(pkg *dzsp.Package, id string, unit Instance, prior *Instance) error {
	old := HasPlayback(x.old, unit.ID)
	switch x.options.Playback {
	case KeepPlayback:
		if old && (prior == nil || fingerprint(prior) != fingerprint(unit)) {
			return contract.Error("source_changed", unit.ID, "review playback again or explicitly remove it before changing the instance")
		}
		return nil
	case RemovePlayback:
		return nil
	case IncludePlayback:
	default:
		return invalid(id, "unknown playback choice")
	}
	mf, err := pkg.Manifest()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(mf.Exports, func(e dzsp.Export) bool { return e.ID == id })
	if i < 0 || mf.Exports[i].Playback == "" {
		if old {
			return contract.Error("source_changed", unit.ID, "remove the previous control before updating")
		}
		return nil
	}
	target := mf.Exports[i].Playback
	if !pkgmanager.Enabled("playback") {
		return contract.Error("execution_disabled", target, "playback handlers are disabled")
	}
	desc, err := pkg.Describe(target)
	if err != nil {
		return err
	}
	for _, capability := range desc.Requires {
		if capability != reaction.Capability && !slices.Contains(x.options.Manager.Capabilities, capability) {
			return contract.Error("unsupported_capability", target, capability)
		}
	}
	h, err := pkg.Handler(target)
	if err != nil {
		return err
	}
	license, err := pkg.Read(mf.LicenseFile)
	if err != nil {
		return err
	}
	h.Instance = unit.ID
	// Input is strictly the declared public record. Never infer additional
	// fields from a component input, table, filesystem path or binding.
	p, err := reactive.Publish(h, fmt.Sprintf("%s@%s / %s\n%s", mf.ID, mf.Version, target, license))
	if err != nil {
		return err
	}
	x.playback, err = record(p)
	if err == nil {
		x.report.Playback = target
	}
	return err
}

func (x *builder) patchPlayback(patch O) error {
	if x.playback == nil && (x.options.Playback != RemovePlayback || !HasPlayback(x.old, x.binding.ID)) {
		return nil
	}
	list := slices.Clone(store.List(x.old[reactive.Field]))
	index := slices.IndexFunc(list, func(v any) bool { return programOwner(v) == x.binding.ID })
	switch {
	case x.playback == nil:
		list = slices.DeleteFunc(list, func(v any) bool { return programOwner(v) == x.binding.ID })
		x.report.Playback = "removed"
	case index < 0:
		list = append(list, x.playback)
	default:
		list[index] = x.playback
	}
	if len(list) > 0 {
		if _, err := reactive.Parse(O{x.scene: list}); err != nil {
			return err
		}
	}
	patch[reactive.Field] = list
	return nil
}

func (x *builder) validatePlayback(c *Candidate) error {
	p, err := store.PreviewBook(x.head.Plan, c.Commands)
	if err != nil {
		return err
	}
	var program reactive.Program
	if err := decode(x.playback, &program); err != nil {
		return err
	}
	return p.Book.CheckControl(x.scene, program)
}
