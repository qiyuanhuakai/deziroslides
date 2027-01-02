package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type libraryReview struct {
	c              *compose.Candidate
	next, original *store.Plan
	initial        int
}

// Build a complete, validated scene for an ordinary edit and a pair of
// synchronized whole-deck previews if a hand adjustment is at risk.
func prepareLibraryReview(ctx context.Context, c *compose.Candidate, scene, page string, step int) (*libraryReview, error) {
	plan, err := c.Preview(store.Task{})
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	review := &libraryReview{c: c, initial: step}
	if c.Review {
		for _, v := range []struct {
			plan   *store.Plan
			output **store.Plan
		}{
			{c.Head.Plan, &review.original}, {plan, &review.next},
		} {
			route, e := v.plan.Route("", true)
			if e != nil {
				return nil, e
			}
			*v.output, e = route.Playback(false)
			if e != nil {
				return nil, e
			}
		}
		review.initial = 1
		for i, stop := range review.original.Stops {
			if stop.SlideID == page {
				review.initial = i + 1
				if stop.Index >= step {
					break
				}
			}
		}
	} else {
		review.next, err = plan.InspectScene(scene)
		if err != nil {
			return nil, err
		}
		// Show the first visible step of the affected animation even when
		// the editor itself is at the initial state.
		if review.initial == 0 && len(review.next.Steps) > 0 {
			review.initial = 1
		}
	}
	return review, ctx.Err()
}

func (d *editDialog) packagePreview(fresh bool, generate func(context.Context, store.Snapshot) (*compose.Candidate, error)) error {
	head, err := d.editorHead()
	if err != nil {
		return err
	}
	ctx := d.packageContext()
	scene, page, step := d.scene, d.page, d.cv.Index
	var review *libraryReview
	d.async(func() error {
		c, err := generate(ctx, head)
		if err == nil {
			review, err = prepareLibraryReview(ctx, c, scene, page, step)
		}
		if err != nil {
			diag := contract.Explain(err)
			diag.Path = strings.TrimRight(page+" / "+scene+" / "+diag.Path, " /")
			return diag
		}
		return nil
	}, func() {
		if _, err := d.editorHead(); err != nil {
			d.report(err)
			return
		}
		v := d.newDialog("pkgReview", 970)
		v.rev, v.scene, v.page = d.rev, d.scene, d.page
		v.build = func() {
			if review.c.Review {
				v.hint(v.T("pkgReviewHint"))
			}
			v.planPlayer(review.original, review.next, review.initial)
			for _, r := range review.c.Reports {
				v.hint(fmt.Sprintf(v.T("pkgReport"), r.Added, r.Updated, r.Removed, len(r.Preserved)))
			}
		}
		if review.c.Review {
			v.cancelKey = "pkgKeep"
			v.ok = v.T("pkgUseNew")
		} else {
			v.title = d.title
			v.footer = func() { v.Button(v.T("pkgRetry"), false, false, d.show) }
			if fresh {
				v.ok = v.T("pkgInsertHere")
			}
		}
		v.apply = func() error {
			if _, err := v.editorHead(); err != nil {
				return err
			}
			// Apply the exact approved patch once. Do not run Lua or read
			// packages a second time, and create a single undo record.
			return v.commands(review.c.Commands, nil)
		}
		v.show()
	})
	return nil
}
