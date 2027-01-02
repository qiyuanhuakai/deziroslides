package exporter

import (
	"context"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"weak"

	"github.com/qiyuanhuakai/deziroslides/internal/authorinput"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type Options struct {
	Sequence    bool     `json:"sequence,omitempty"`
	Timing      string   `json:"timing,omitempty"`
	FPS         int      `json:"fps,omitempty"`
	Resolution  string   `json:"resolution,omitempty"`
	Quality     string   `json:"quality,omitempty"`
	HoldMS      *float64 `json:"hold_ms,omitempty"`
	RecordingID string   `json:"recording_id,omitempty"`
	Visits      string   `json:"visits,omitempty"`
	Narration   bool     `json:"narration,omitempty"`
	Ink         bool     `json:"annotations,omitempty"`
	Laser       bool     `json:"laser,omitempty"`
	Transparent bool     `json:"transparent,omitempty"`
	Background  string   `json:"background,omitempty"`
	From        string   `json:"from,omitempty"`
	To          string   `json:"to,omitempty"`

	PPTXMode   string   `json:"pptx_mode,omitempty"`
	PPTXText   string   `json:"pptx_text,omitempty"`
	PPTXViews  string   `json:"pptx_views,omitempty"`
	PPTXMorph  string   `json:"pptx_morph,omitempty"`
	PPTXNative []string `json:"pptx_native,omitempty"`
	PPTXRaster []string `json:"pptx_raster,omitempty"`
	PPTXVideo  bool     `json:"pptx_video,omitempty"`
	PPTXClips  []string `json:"pptx_clips,omitempty"`
	PPTXPlay   string   `json:"pptx_play,omitempty"`
	Detailed   bool     `json:"detailed,omitempty"`

	PlayerTheme   string    `json:"player_theme,omitempty"`
	PlayerDark    bool      `json:"player_dark,omitempty"`
	Verify        bool      `json:"verify,omitempty"`
	Folder        bool      `json:"folder,omitempty"`
	Reading       bool      `json:"reading,omitempty"`
	Revision      uint64    `json:"-"`
	Target        string    `json:"target,omitempty"`
	Visual        bool      `json:"visual,omitempty"`
	Elements      []string  `json:"element_ids,omitempty"`
	MinProjected  float64   `json:"min_projected_px,omitempty"`
	Pages         string    `json:"pages,omitempty"`
	States        string    `json:"states,omitempty"`
	Route         string    `json:"route,omitempty"`
	IncludeHidden bool      `json:"include_hidden,omitempty"`
	Standard      bool      `json:"standard,omitempty"`
	Notes         bool      `json:"notes,omitempty"`
	Supplements   bool      `json:"supplements,omitempty"`
	Scale         float64   `json:"scale,omitempty"`
	Width         int       `json:"width,omitempty"`
	Height        int       `json:"height,omitempty"`
	NamedView     string    `json:"named_view,omitempty"`
	Camera        store.O   `json:"camera,omitempty"`
	Position      *float64  `json:"position_ms,omitempty"`
	Stage         string    `json:"stage,omitempty"`
	Progress      *float64  `json:"progress,omitempty"`
	SceneID       string    `json:"scene_id,omitempty"`
	Mode          string    `json:"mode,omitempty"`
	ViewIDs       []string  `json:"view_ids,omitempty"`
	Interactions  []store.O `json:"interactions,omitempty"`
	Language      string    `json:"language,omitempty"`
}
type Still struct {
	Build     bool     `json:"build,omitempty"`
	Position  *float64 `json:"position_ms,omitempty"`
	Variant   string   `json:"variant,omitempty"`
	ViewIDs   []string `json:"view_ids,omitempty"`
	ViewScene string   `json:"view_scene,omitempty"`
	ViewStep  *int     `json:"view_step,omitempty"`
	Snapshot  store.O  `json:"snapshot,omitempty"`
	Index     int      `json:"index"`
	Page      int      `json:"page"`
	Route     int      `json:"route"`
	Step      int      `json:"step"`
	Scene     string   `json:"scene,omitempty"`
	Subplan   bool     `json:"subplan,omitempty"`
}
type Delivery struct {
	pictures     map[string]weak.Pointer[OfficeObject]
	Timeline     *Timeline   `json:"-"`
	OfficeReport store.O     `json:"-"`
	SourceBook   *store.Book `json:"-"`

	Renderer     string              `json:"renderer,omitempty"`
	Fallback     []any               `json:"fallback,omitempty"`
	Observations []stage.Observation `json:"-"`
	Plan         *store.Plan         `json:"plan"`
	Options      Options             `json:"options"`
	States       []Still             `json:"states"`
	Format       string              `json:"format"`
	Width        int                 `json:"width"`
	Height       int                 `json:"height"`
	Warnings     []store.Problem     `json:"warnings,omitempty"`
}

func fail(code, key string, ids ...string) error {
	return &store.Problem{Code: code, Path: "/" + key, IDs: ids}
}
func pageSet(s string, max int) (map[int]bool, error) {
	if s == "" || s == "all" {
		return nil, nil
	}
	included := map[int]bool{}
	for _, part := range strings.Split(s, ",") {
		a, b, interval := strings.Cut(strings.TrimSpace(part), "-")
		start, err := strconv.Atoi(a)
		if err != nil || start < 1 || start > max {
			return nil, fail("INVALID_PAGES", "pages", part)
		}
		end := start
		if interval {
			end, err = strconv.Atoi(b)
			if err != nil || end < start || end > max {
				return nil, fail("INVALID_PAGES", "pages", part)
			}
		}
		for i := start; i <= end; i++ {
			included[i] = true
		}
	}
	return included, nil
}
func selectRoute(p *store.Plan, o Options) (*store.Plan, error) {
	route, err := p.Route(o.Route, o.IncludeHidden)
	if err != nil {
		return nil, err
	}
	max := 1
	if p.Book != nil {
		max = len(p.Book.Pages)
	}
	pages, e := pageSet(o.Pages, max)
	if e != nil {
		return nil, e
	}
	if p.Book == nil || pages == nil {
		return route, nil
	}
	var order []store.Page
	for _, stop := range route.Stops {
		if stop.Index != 0 || !pages[stop.Number] {
			continue
		}
		item, _ := p.Book.Page(stop.SlideID)
		order = append(order, item)
	}
	if len(order) == 0 {
		return nil, fail("EMPTY_ROUTE", "pages")
	}
	return p.ForRoutePages(order, o.Route), nil
}

// ViewportSize shares the same aspect ratio, dimension and area limits
// between isolated candidate captures and the corresponding layout gate.
func ViewportSize(doc store.O, o Options) (int, int, error) { return dimensions(doc, o) }
func dimensions(doc store.O, o Options) (int, int, error) {
	w, h := store.Viewport(doc)
	scale := o.Scale
	if scale == 0 {
		scale = 1
	}
	width, height := float64(o.Width), float64(o.Height)
	switch {
	case scale <= 0 || scale > 32 || o.Width < 0 || o.Height < 0:
		return 0, 0, fail("INVALID_SIZE", "scale")
	case o.Width > 0 && o.Height > 0:
	case o.Width > 0:
		height = h * width / w
	case o.Height > 0:
		width = w * height / h
	default:
		width = w * scale
		height = h * scale
	}
	if width < 1 || height < 1 || width > 16384 || height > 16384 || width*height > 80000000 {
		return 0, 0, fail("INVALID_SIZE", "viewport")
	}
	return int(math.Round(width)), int(math.Round(height)), nil
}

func PlanDelivery(p *store.Plan, extension string, o Options) (*Delivery, error) {
	format := strings.ToLower(strings.TrimPrefix(extension, "."))
	if o.PlayerTheme != "" || o.PlayerDark || o.Standard {
		if format != "html" || o.Sequence {
			return nil, fail("HTML_ONLY", "format")
		}
		if o.PlayerTheme != "" && (desktop.Prefs{Material: o.PlayerTheme}).ThemeKey() != o.PlayerTheme {
			return nil, fail("INVALID_PLAYER_THEME", "player_theme")
		}
	}
	if format == "mp4" || format == "sequence" || o.Sequence {
		return planMovie(p, format, o)
	}
	if o.movieOptions() {
		return nil, fail("MOVIE_ONLY", "format")
	}
	switch format {
	case "html", "pdf", "png", "pptx":
	default:
		return nil, fail("UNSUPPORTED_FORMAT", "filename")
	}
	if format != "html" && (o.Folder || o.Reading || o.Verify) {
		return nil, fail("HTML_ONLY", "format")
	}
	if !slices.Contains([]string{"", "auto", "html", "web", "native", "mygo"}, o.Target) {
		return nil, fail("INVALID_RENDERER", "target")
	}
	if o.Language == "" {
		o.Language = "zh"
	}
	if !slices.Contains([]string{"zh", "en"}, o.Language) {
		return nil, fail("INVALID_LANGUAGE", "language")
	}
	if len(o.Interactions) > 512 {
		return nil, fail("EXPRESSION_LIMIT", "interactions")
	}
	if o.Mode != "" && !slices.Contains([]string{"single", "pair", "four", "overview", "focus", "row", "summary"}, o.Mode) {
		return nil, fail("INVALID_COMPARISON", "mode")
	}
	if o.Stage == "" && o.Progress != nil {
		return nil, fail("INVALID_PROGRESS", "progress")
	}
	if len(o.ViewIDs) > 0 && o.Mode == "" {
		return nil, fail("INVALID_COMPARISON", "view_ids")
	}
	if o.NamedView != "" && len(o.Camera) > 0 {
		return nil, fail("INVALID_CAMERA", "named_view", o.NamedView)
	}
	if format == "html" && (o.Position != nil || len(o.Camera) != 0 || o.NamedView != "" || o.Stage != "" || o.Mode != "" || len(o.Interactions) > 0) {
		return nil, fail("STATIC_ONLY", "stage")
	}
	route, err := selectRoute(p, o)
	if err != nil {
		return nil, err
	}
	// Preserve explicit snapshots and the opt-in image mode. Only ordinary
	// slide builds have a single authored object tree for all click groups.
	var builds map[string]bool
	if format == "pptx" && o.PPTXMode != "image" && o.Position == nil && o.Stage == "" && o.Mode == "" && len(o.Interactions) == 0 && (o.States == "" || o.States == "all" || o.States == "final") {
		builds = officeBuildScenes(route, o.SceneID)
		if len(builds) > 0 && o.PPTXMode == "" {
			o.PPTXMode = "editable"
		}
	}
	if err := o.checkOffice(format); err != nil {
		return nil, err
	}
	d := &Delivery{Options: o, Format: format, SourceBook: p.Book, Warnings: authorinput.Warnings(context.Background(), route)}
	d.Width, d.Height, err = dimensions(p.Doc, o)
	if err != nil {
		return nil, err
	}
	if format == "pptx" {
		if _, _, e := slideExtent(d.Width, d.Height); e != nil {
			return nil, e
		}
	}
	if o.Progress != nil && (math.IsNaN(*o.Progress) || *o.Progress < 0 || *o.Progress > 1) {
		return nil, fail("INVALID_PROGRESS", "progress")
	}
	if o.Position != nil && (math.IsNaN(*o.Position) || *o.Position < 0) {
		return nil, fail("INVALID_POSITION", "position_ms")
	}
	for k, v := range o.Camera {
		n := store.Num(v, math.NaN())
		if !slices.Contains([]string{"x", "y", "zoom", "perspective", "tiltX", "tiltY", "roll"}, k) || math.IsNaN(n) || math.IsInf(n, 0) || k == "zoom" && n <= 0 || k == "perspective" && n < 100 {
			return nil, fail("INVALID_CAMERA", "camera", k)
		}
	}
	if format == "html" {
		d.Plan, err = publicHTML(route, o.Standard, o.Notes)
	} else {
		d.Plan, err = route.Playback(o.Notes && format == "pptx" && route.Book == nil)
	}
	if err != nil {
		return nil, err
	}
	if err = checkResources(route, d.Plan); err != nil {
		return nil, err
	}
	if format == "html" {
		meta := store.Obj(d.Plan.Doc["meta"])
		meta["x-reading"] = readingUnits(route, o.Route)
		disabled := store.Obj(meta[reactive.Disabled])
		for _, id := range slices.Sorted(maps.Keys(disabled)) {
			d.Warnings = append(d.Warnings, store.Problem{Code: "PLAYBACK_SAVED_STATE", Path: "/scenes/" + id, IDs: []string{id, store.Str(disabled[id])}})
		}
	}
	if format != "html" {
		assets := store.Obj(store.Obj(d.Plan.Doc["meta"])["x-assets"])
		for _, key := range slices.Sorted(maps.Keys(assets)) {
			asset := assets[key]
			if store.Obj(asset)["mediaType"] == "video/mp4" {
				delete(assets, key)
				d.Warnings = append(d.Warnings, store.Problem{Code: "VIDEO_POSTER", Path: "/assets/" + key, IDs: []string{key}})
			}
		}
	}
	if route.Book != nil {
		for _, w := range route.Book.Warnings {
			if len(w.IDs) > 0 && slices.ContainsFunc(route.Stops, func(z store.Stop) bool { return z.SceneID == w.IDs[0] }) {
				d.Warnings = append(d.Warnings, w)
			}
		}
	}
	states := o.States
	if states == "" {
		states = "final"
	}
	stops := route.Stops
	if len(stops) == 0 {
		for i := 0; i <= len(route.Steps); i++ {
			stops = append(stops, store.Stop{Index: i, Count: len(route.Steps), StepID: route.ID(i), Number: 1})
		}
	}
	requested := strings.Split(states, ",")
	matched := map[string]bool{}
	warned := map[string]bool{}
	features := map[string]sceneDelivery{}
	runtime := store.Obj(store.Obj(d.Plan.Doc["meta"])["x-scenes"])
	for i, stop := range stops {
		if o.SceneID != "" && stop.SceneID != o.SceneID {
			continue
		}
		if o.NamedView != "" {
			if route.Book == nil {
				continue
			}
			def := route.Book.Get("scenes", stop.SceneID)
			saved := store.Find(def, "namedViews", o.NamedView)
			if saved == nil || store.IsPrivate(saved) {
				continue
			}
		}
		if o.Stage != "" || o.Mode != "" {
			if route.Book == nil {
				return nil, fail("STAGE_CONFLICT", "stage", o.Stage)
			}
			def := route.Book.Get("scenes", stop.SceneID)
			if len(store.List(def["views"])) == 0 || o.Stage != "" && store.Find(def, "stages", o.Stage) == nil {
				continue
			}
			for _, view := range o.ViewIDs {
				if store.Find(def, "views", view) == nil {
					return nil, fail("DANGLING_VIEW", "view_ids", view)
				}
			}
		}
		include := false
		for _, choice := range requested {
			key := strings.TrimSpace(choice)
			if key == "" {
				return nil, fail("INVALID_STATES", "states")
			}
			// Automatic entrances are part of page arrival. Their raw starting
			// pose is addressable explicitly but is not a second speaker stop.
			entering := stop.Index == 0 && i < len(route.Steps) && route.Steps[i].Enter
			hit := key == "all" && !entering || key == "base" && stop.Index == 0 || key == "final" && (i+1 == len(stops) || stops[i+1].SlideID != stop.SlideID)
			if key != "all" && key != "base" && key != "final" {
				hit = key == strconv.Itoa(stop.Index) || key == fmt.Sprintf("%d.%d", stop.Number, stop.Index) || key == stop.StepID
				if hit {
					matched[choice] = true
				}
			} else {
				matched[choice] = true
			}
			include = include || hit
		}
		feature, seen := features[stop.SceneID]
		if !seen {
			feature = sceneFeatures(route.Book, stop.SceneID, store.Obj(runtime[stop.SceneID]))
			features[stop.SceneID] = feature
		}
		// Keep each comparison board and authored teaching stop by default.
		// Respect explicit snapshots and ordinary one-slide builds.
		if d.Editable() && o.States == "" && o.Position == nil && o.Stage == "" && o.Mode == "" && !o.PPTXVideo && len(o.Interactions) == 0 && (feature.sequence || len(d.officeViews(stop.SceneID)) > 0) {
			include = !(stop.Index == 0 && i < len(route.Steps) && route.Steps[i].Enter)
		}
		if !include || builds[stop.SceneID] && i+1 < len(stops) && stops[i+1].SlideID == stop.SlideID {
			continue
		}
		if o.Position != nil && *o.Position > float64(route.At(i).Duration) {
			return nil, fail("INVALID_POSITION", "position_ms", stop.SlideID, stop.StepID)
		}
		if !warned[stop.SceneID] && len(store.List(store.Obj(runtime[stop.SceneID])["composites"])) > 0 && (format == "html" || d.Editable()) {
			code := "PPTX_COMPOSITE"
			if format == "html" {
				code = "HTML_DECORATIONS"
				warned[stop.SceneID] = true
			}
			d.Warnings = append(d.Warnings, store.Problem{Code: code, Path: "/scenes/" + stop.SceneID + "/composites", IDs: []string{stop.SceneID}})
		}
		if format != "html" && route.Book != nil && !warned[stop.SceneID] {
			warn := func(code string) {
				d.Warnings = append(d.Warnings, store.Problem{Code: code, Path: "/scenes/" + stop.SceneID, IDs: []string{stop.SceneID}})
			}
			if feature.live {
				warn("STATIC_INTERACTION")
			}
			if d.Editable() && feature.sequence && !builds[stop.SceneID] && !o.PPTXVideo {
				warn("PPTX_LESSON_STATES")
			}
			if feature.effects && !o.PPTXVideo {
				warn("STATIC_MOTION")
			}
			warned[stop.SceneID] = true
		}
		d.States = append(d.States, Still{Build: builds[stop.SceneID], Index: i, Page: stop.Number, Route: stop.Route + 1, Step: stop.Index, Scene: stop.SceneID})
	}
	if o.Supplements && p.Book != nil && format != "html" {
		meta := store.Obj(d.Plan.Doc["meta"])
		aux := store.Ensure(meta, "x-subplans")
		for _, v := range store.List(p.Doc["scenes"]) {
			sc := store.Obj(v)
			id := store.Str(sc["id"])
			if sc["supplement"] != true || p.Book.Roots[id] != nil || store.IsPrivate(sc) {
				continue
			}
			if o.SceneID != "" && o.SceneID != id {
				continue
			}
			if o.NamedView != "" {
				saved := store.Find(sc, "namedViews", o.NamedView)
				if saved == nil || store.IsPrivate(saved) {
					continue
				}
			}
			if o.Stage != "" || o.Mode != "" || o.Position != nil {
				continue
			}
			if aux[id] == nil {
				extra, e := p.Supplement(id)
				if e != nil {
					return nil, e
				}
				aux[id] = extra
			}
			n := len(p.Book.Scenes[id].Steps)
			if states == "all" && o.SceneID == id {
				for j := 0; j <= n; j++ {
					d.States = append(d.States, Still{Scene: id, Index: j, Step: j, Subplan: true, Route: 1})
				}
				matched[states] = true
				continue
			}
			if states == "base" {
				n = 0
			}
			d.States = append(d.States, Still{Scene: id, Index: n, Step: n, Subplan: true, Route: len(d.States) + 1})
			matched[states] = true
		}
	}
	if len(d.States) == 0 {
		if o.NamedView != "" {
			return nil, fail("UNKNOWN_CAMERA_VIEW", "named_view", o.NamedView)
		}
		if o.Stage != "" {
			return nil, fail("STAGE_CONFLICT", "stage", o.Stage)
		}
		if o.Mode != "" {
			return nil, fail("INVALID_COMPARISON", "mode")
		}
		return nil, fail("INVALID_STATES", "states", states)
	}
	for _, name := range requested {
		if !matched[name] {
			return nil, fail("INVALID_STATES", "states", name)
		}
	}
	for _, use := range d.Plan.FontReport() {
		if use.Code == "" {
			continue
		}
		d.Warnings = append(d.Warnings, store.Problem{Code: use.Code, Path: "/scenes/" + use.Scene + "/elements/" + use.ID + "/style/fontFamily", IDs: []string{use.Scene, use.ID, use.Family}})
	}
	if o.PPTXViews == "sequential" {
		if err := d.sequenceOfficeViews(); err != nil {
			return nil, err
		}
	}
	if err := d.CheckOfficeSelection(); err != nil {
		return nil, err
	}
	return d, nil
}
func hasInteractiveCue(p *store.Plan) bool {
	if p == nil {
		return false
	}
	for _, s := range p.Steps {
		for _, m := range s.Motion {
			if m.Spec["kind"] == "compare" {
				return true
			}
		}
	}
	return false
}

func (d *Delivery) Names(filename string) []string {
	if d.Format != "png" || len(d.States) == 1 {
		return []string{filename}
	}
	prefix := strings.TrimSuffix(filename, filepath.Ext(filename))
	names := make([]string, len(d.States))
	for i, z := range d.States {
		names[i] = fmt.Sprintf("%s-r%03d-p%03d-s%03d.png", prefix, z.Route, z.Page, z.Step)
	}
	return names
}
