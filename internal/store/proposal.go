package store

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

// Proposals carry the original values of edited fields only. This provides
// three-way comparison after closing the editor without an extra copy of
// unrelated media, privately annotated pages or the entire undo log.
type ChangeGroup struct {
	ID         string       `json:"id"`
	Title      string       `json:"title,omitempty"`
	Requires   []string     `json:"requires,omitempty"`
	Operations []any        `json:"operations,omitempty"`
	Changes    []Difference `json:"changes,omitempty"`
	Summary    Result       `json:"summary"`
}
type Proposal struct {
	ID         string        `json:"proposal_id"`
	DocumentID string        `json:"document_id"`
	Base       uint64        `json:"base_revision"`
	Task       Task          `json:"task"`
	Groups     []ChangeGroup `json:"groups"`
	Created    int64         `json:"created"`
	Duration   int           `json:"duration_ms"`
	Digest     string        `json:"digest"`
	stamp      dzs.Fingerprint
}
type Comparison struct {
	Plan      *Plan        `json:"-"`
	Revision  uint64       `json:"revision"`
	Selected  []string     `json:"selected"`
	Conflicts []O          `json:"conflicts"`
	Changes   []Difference `json:"changes"`
	Digest    string       `json:"review_digest"`
	Warnings  []Problem    `json:"warnings,omitempty"`
}

func (s Snapshot) DocumentID() string {
	if s.Origin != nil {
		if id := s.Origin.ID(); id != "" {
			return id
		}
		if s.Origin.sessionID != "" {
			return s.Origin.sessionID
		}
	}
	return "unsaved-" + Digest(s.Path)[:16]
}

func (s Snapshot) Candidate(commands []any, task Task) (*Plan, Result, error) {
	// No Adopt: candidate creation must never affect live revision or history.
	shadow := &Store{current: s.Plan, saved: s.Plan, origin: s.Origin, revision: s.Revision}
	res, err := shadow.CommandsFor(s.Revision, commands, true, false, task)
	if err != nil {
		return nil, res, err
	}
	next := shadow.Read()
	if err = ValidateReferences(next.Plan); err != nil {
		return nil, res, err
	}
	return next.Plan, res, nil
}
func normalizeCommands(raw []any) []any {
	cmds := make([]any, 0, len(raw))
	for _, v := range raw {
		c := Copy(Obj(v))
		if c == nil {
			cmds = append(cmds, O{})
			continue
		}
		if !Has(c, "type") {
			c["type"] = c["kind"]
			delete(c, "kind")
		}
		cmds = append(cmds, c)
	}
	return cmds
}

func PrepareProposal(s Snapshot, task Task, groups []ChangeGroup) (*Proposal, *Plan, error) {
	return prepareProposal(s, task, groups, nil)
}

// Amend leaves all unedited groups as field deltas. Re-executing their
// commands would regenerate random IDs or overwrite later manual edits.
func (p *Proposal) Amend(s Snapshot, changes []ChangeGroup) (*Proposal, *Plan, error) {
	if s.DocumentID() != p.DocumentID {
		return nil, nil, issue("DOCUMENT_MISMATCH", "/document_id")
	}
	if len(changes) == 0 {
		return nil, nil, issue("INVALID_GROUP", "/groups")
	}
	groups := slices.Clone(p.Groups)
	retained := map[string]ChangeGroup{}
	for _, g := range p.Groups {
		retained[g.ID] = g
	}
	changed := map[string]bool{}
	for _, g := range changes {
		if changed[g.ID] {
			return nil, nil, issue("INVALID_GROUP", "/groups", g.ID)
		}
		changed[g.ID] = true
		delete(retained, g.ID)
		if n := slices.IndexFunc(groups, func(old ChangeGroup) bool { return old.ID == g.ID }); n >= 0 {
			groups[n] = g
		} else {
			groups = append(groups, g)
		}
	}
	return prepareProposal(s, p.Task, groups, retained)
}
func prepareProposal(s Snapshot, task Task, groups []ChangeGroup, retained map[string]ChangeGroup) (*Proposal, *Plan, error) {
	if len(groups) == 0 || len(groups) > 512 {
		return nil, nil, issue("INVALID_GROUP", "/groups")
	}
	if task.ID == "" {
		task.ID = Unique("task")
	}
	if task.Mode != "" && !slices.Contains([]string{"suggest", "proposal", "direct"}, task.Mode) {
		return nil, nil, issue("INVALID_MODE", "/mode")
	}
	proposal := &Proposal{ID: uuid.NewString(), DocumentID: s.DocumentID(), Base: s.Revision, Task: task, Created: time.Now().Unix()}
	cur := s
	seen := map[string]bool{}
	prior := map[string]string{}
	var refs proposalLinks
	impact := map[string]bool{}
	shared := false
	for _, input := range groups {
		g := ChangeGroup{ID: input.ID, Title: input.Title, Requires: slices.Clone(input.Requires), Operations: normalizeCommands(input.Operations)}
		if g.ID == "" || seen[g.ID] || len(g.Operations) == 0 {
			return nil, nil, issue("INVALID_GROUP", "/groups", g.ID)
		}
		missing := slices.IndexFunc(g.Requires, func(id string) bool { return !seen[id] })
		if missing >= 0 {
			if original, ok := retained[g.ID]; ok {
				proposal.Groups = append(proposal.Groups, original)
				continue
			}
			return nil, nil, issue("MISSING_PREREQUISITE", "/groups", g.ID, g.Requires[missing])
		}
		var next *Plan
		var summary Result
		if original, ok := retained[g.ID]; ok {
			original.Requires = nil // prerequisites were checked on the accumulated candidate above
			tmp := *proposal
			tmp.Groups = []ChangeGroup{original}
			view, e := tmp.Review(cur, []string{g.ID}, nil)
			if e != nil {
				return nil, nil, e
			}
			if len(view.Conflicts) > 0 {
				return nil, nil, issue("EDIT_CONFLICT", "/groups", g.ID)
			}
			next, summary = view.Plan, original.Summary
		} else {
			var err error
			next, summary, err = cur.Candidate(g.Operations, task)
			if err != nil {
				return nil, nil, err
			}
		}
		g.Summary = summary
		g.Changes = Differences(cur.Doc, next.Doc)
		for i := range g.Changes {
			item := &g.Changes[i]
			t := targetOf(next, *item)
			if t.scene != "" {
				impact[t.scene] = true
			}
			if next.Book != nil && (t.collection == "entities" || t.collection == "components" || t.collection == "datasets") {
				downstream := next.Book.Semantics.Trace(recordKey(t.collection, t.record), false)
				if len(downstream) > 1 {
					shared = true
				}
				for _, target := range downstream {
					k := targetOf(next, Difference{Path: target})
					if k.scene != "" {
						impact[k.scene] = true
					}
				}
			}
			for _, d := range summary.Preferred {
				if d.Path == item.Path {
					item.Protection, item.Reason = d.Protection, d.Reason
				}
			}
			for k := item.Path; k != ""; k = k[:strings.LastIndexByte(k, '/')] {
				if dep := prior[k]; dep != "" && dep != g.ID && !slices.Contains(g.Requires, dep) {
					g.Requires = append(g.Requires, dep)
				}
			}
			prior[item.Path] = g.ID
		}
		if len(groups) > 1 {
			refs.infer(&g, proposal.Groups)
		}
		if len(g.Requires) > 0 {
			for _, prev := range proposal.Groups {
				if slices.Contains(g.Requires, prev.ID) && len(prev.Summary.Skipped) > 0 {
					return nil, nil, issue("DEPENDENCY_SKIPPED", "/groups", g.ID, prev.ID)
				}
			}
		}
		seen[g.ID] = true
		proposal.Groups = append(proposal.Groups, g)
		cur.Plan = next
	}
	if task.Mode == "" {
		proposal.Task.Mode = "direct"
		if len(impact) > 1 || shared || len(groups) > 1 {
			proposal.Task.Mode = "proposal"
		}
	}
	for _, step := range cur.Steps {
		proposal.Duration += step.Duration
	}
	proposal.seal()
	return proposal, cur.Plan, nil
}
func (p *Proposal) seal() { p.Digest = ""; p.Digest = Digest(p) }
func (p *Proposal) selection(ids []string) ([]ChangeGroup, error) {
	if len(ids) == 0 {
		return nil, issue("EMPTY_SELECTION", "/groups")
	}
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	var groups []ChangeGroup
	for _, g := range p.Groups {
		if !set[g.ID] {
			continue
		}
		for _, dep := range g.Requires {
			if !set[dep] {
				return nil, issue("MISSING_PREREQUISITE", "/groups", g.ID, dep)
			}
		}
		groups = append(groups, g)
	}
	if len(groups) != len(ids) {
		return nil, issue("INVALID_GROUP", "/groups")
	}
	return groups, nil
}
func (p *Proposal) All() []string {
	var a []string
	for _, g := range p.Groups {
		a = append(a, g.ID)
	}
	return a
}
func (p *Proposal) Review(s Snapshot, ids []string, decisions O) (*Comparison, error) {
	if p.DocumentID != s.DocumentID() {
		return nil, issue("DOCUMENT_MISMATCH", "/document_id")
	}
	selected, e := p.selection(ids)
	if e != nil {
		return nil, e
	}
	doc := Copy(s.Doc)
	result := &Comparison{Revision: s.Revision, Selected: ids, Conflicts: []O{}}
	blocked := map[string]bool{}
	for _, g := range selected {
		if slices.ContainsFunc(g.Requires, func(id string) bool { return blocked[id] }) {
			blocked[g.ID] = true
			continue
		}
		nconf := len(result.Conflicts)
		// Test the whole group against the same pre-edit candidate. A group's
		// additions must not count as concurrent #order changes.
		apply := []Difference{}
		for _, item := range g.Changes {
			parts := item.segments()
			if len(parts) == 0 || parts[0] == "origins" || parts[0] == "protections" || parts[0] == "recordings" {
				return nil, issue("AUTHOR_ONLY", item.Path)
			}
			current, found := atField(doc, parts)
			if found != item.Removed && equalJSON(current, item.After) {
				continue
			}
			conflict := found == item.Added || !equalJSON(current, item.Before)
			// Both sides may create the same scalar for the first time.
			// Only an existing record with the same logical override target
			// may be replaced. A concurrent addition at another ID is distinct.
			collision := item.Added && found && strings.HasPrefix(parts[len(parts)-1], "@")
			if collision && len(parts) > 1 && parts[len(parts)-2] == "overrides" {
				a, b := Obj(item.After), Obj(current)
				if a["property"] == b["property"] && a["targetId"] == b["targetId"] && a["stepId"] == b["stepId"] && a["scope"] == b["scope"] {
					collision = false
				}
			}
			choice := Obj(decisions[item.Path])
			if choice["use"] == "current" {
				continue
			}
			if choice["use"] == "manual" && Has(choice, "value") && !item.Removed && found && !collision {
				item.Origin = "human"
				item.After = choice["value"]
			} else if conflict && (choice["use"] != "proposed" || !found || collision) {
				result.Conflicts = append(result.Conflicts, O{"group": g.ID, "path": item.Path, "base": item.Before, "current": current, "proposed": item.After, "deleted": !found})
				continue
			}
			apply = append(apply, item)
		}
		if len(result.Conflicts) > nconf {
			blocked[g.ID] = true
			continue
		}
		for _, item := range apply {
			if _, e = replaceField(doc, item.segments(), item); e != nil {
				return nil, e
			}
		}
		for _, item := range apply {
			markOrigins(doc, []Difference{item}, cmp.Or(item.Origin, "ai"))
		}
	}
	if len(result.Conflicts) > 0 {
		return result, nil
	}
	next, e := recompile(doc, s.Plan)
	if e != nil {
		return nil, e
	}
	if e = ValidateMedia(next.Doc); e != nil {
		return nil, e
	}
	if e = ValidateReferences(next); e != nil {
		return nil, e
	}
	result.Changes = Differences(s.Doc, doc)
	if e = enforceFields(s.Plan, next, result.Changes, p.Task, nil); e != nil {
		return nil, e
	}
	if next.Book != nil {
		result.Warnings = next.Book.Warnings
	}
	result.Plan = next
	result.Digest = Digest([]any{p.Digest, s.Revision, ids, decisions, result.Changes})
	return result, nil
}
func (s *Store) CommitReview(p *Proposal, rev uint64, ids []string, decisions O, digest string) (uint64, error) {
	if p.Task.Mode == "suggest" {
		return rev, issue("READ_ONLY_TASK", "/mode")
	}
	r := s.Read()
	if r.Revision != rev {
		return r.Revision, issue("CONFLICT", "/expected_revision")
	}
	review, e := p.Review(r, ids, decisions)
	if e != nil {
		return rev, e
	}
	if len(review.Conflicts) > 0 {
		return rev, issue("EDIT_CONFLICT", "/groups")
	}
	if digest == "" || review.Digest != digest {
		return rev, issue("REVIEW_REQUIRED", "/review_digest")
	}
	return s.changeAs(rev, false, "", func(d O, _ *Plan) error {
		clear(d)
		for k, v := range review.Plan.Doc {
			d[k] = v
		}
		return nil
	}, nil)
}

// A local pending review is an authoring artifact, not a book dependency.
// Only generated UUIDs appear in paths. A cached proposal is scoped to a
// document ID and checked again against current fields and protections.
type ReviewCache struct{ Dir string }

func LocalReviews() ReviewCache {
	dir, e := os.UserConfigDir()
	if e != nil {
		return ReviewCache{}
	}
	return ReviewCache{filepath.Join(dir, "DeziroSlides", "reviews-v1")}
}
func (c ReviewCache) name(doc, id string) (string, error) {
	if c.Dir == "" || doc == "" {
		return "", issue("REVIEW_UNAVAILABLE", "/proposal_id")
	}
	if v, e := uuid.Parse(id); e != nil || v.String() != id {
		return "", issue("INVALID_ID", "/proposal_id")
	}
	return filepath.Join(c.Dir, Digest(doc), id+".json"), nil
}
func (c ReviewCache) Save(ctx context.Context, p *Proposal) error {
	if p.Task.Mode != "proposal" {
		return issue("INVALID_MODE", "/mode")
	}
	path, e := c.name(p.DocumentID, p.ID)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	p.seal()
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	if len(b) > 32<<20 {
		return issue("LIMIT_EXCEEDED", "/groups")
	}
	t := dzs.Transaction{Path: path, Expected: &p.stamp, Overwrite: p.stamp.Exists(), Write: func(w io.Writer) error { _, err := w.Write(b); return err }}
	if e = t.Run(ctx); e != nil {
		return e
	}
	p.stamp, e = dzs.Baseline(path)
	return e
}
func (c ReviewCache) Load(doc, id string) (*Proposal, error) {
	path, e := c.name(doc, id)
	if e != nil {
		return nil, e
	}
	stamp, e := dzs.Baseline(path)
	if e != nil || !stamp.Exists() || stamp.Size > 32<<20 {
		return nil, issue("NOT_FOUND", "/proposal_id", id)
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var p Proposal
	if json.Unmarshal(raw, &p) != nil || p.ID != id || p.DocumentID != doc || p.Task.Mode != "proposal" || stamp.Digest != dzs.Sum(raw) {
		return nil, issue("INVALID_PROPOSAL", "/proposal_id", id)
	}
	before := p.Digest
	p.seal()
	if before == "" || p.Digest != before {
		return nil, issue("INVALID_PROPOSAL", "/digest")
	}
	p.stamp = stamp
	return &p, nil
}

// Visit yields a verified proposal once at a time. Consumers can retain
// summaries without keeping full operations in memory or reading a file
// twice. A view that closes or changes document can cancel the scan.
func (c ReviewCache) Visit(ctx context.Context, doc string, visit func(*Proposal)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if doc == "" || c.Dir == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(c.Dir, Digest(doc)))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, v := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if v.IsDir() || !strings.HasSuffix(v.Name(), ".json") {
			continue
		}
		p, err := c.Load(doc, strings.TrimSuffix(v.Name(), ".json"))
		if err != nil {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		visit(p)
	}
	return ctx.Err()
}

func (c ReviewCache) List(doc string) []O {
	a := []O{}
	_ = c.Visit(context.Background(), doc, func(p *Proposal) {
		a = append(a, O{"proposal_id": p.ID, "digest": p.Digest, "task_id": p.Task.ID, "created": p.Created, "group_count": len(p.Groups), "base_revision": p.Base, "title": cmp.Or(p.Task.Reason, p.Task.ID)})
	})
	slices.SortFunc(a, func(x, y O) int { return cmp.Compare(y["created"].(int64), x["created"].(int64)) })
	return a
}
func (c ReviewCache) Remove(p *Proposal) error {
	path, e := c.name(p.DocumentID, p.ID)
	if e != nil {
		return e
	}
	stamp, e := dzs.Baseline(path)
	if e != nil || !stamp.Equal(p.stamp) {
		return issue("CONFLICT", "/proposal_id")
	}
	return os.Remove(path)
}

// Keep the downstream groups unresolved if a prerequisite was rejected.
func (c ReviewCache) Finish(ctx context.Context, p *Proposal, ids []string, accepted bool) error {
	if len(ids) == 0 {
		return issue("EMPTY_SELECTION", "/groups")
	}
	p.Groups = slices.DeleteFunc(p.Groups, func(g ChangeGroup) bool { return slices.Contains(ids, g.ID) })
	if len(p.Groups) == 0 {
		return c.Remove(p)
	}
	if accepted {
		for i := range p.Groups {
			p.Groups[i].Requires = slices.DeleteFunc(p.Groups[i].Requires, func(id string) bool { return slices.Contains(ids, id) })
		}
	}
	return c.Save(ctx, p)
}

// Revisions of a pending proposal use the same local identity and optimistic
// file stamp. A previous review digest cannot authorize the new contents.
func (c ReviewCache) Replace(ctx context.Context, old, next *Proposal) error {
	if old.DocumentID != next.DocumentID || Digest(old.Task) != Digest(next.Task) {
		return issue("TASK_MISMATCH", "/task_id")
	}
	next.ID = old.ID
	next.stamp = old.stamp
	next.Created = old.Created
	return c.Save(ctx, next)
}
