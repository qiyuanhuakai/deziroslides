package main

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"syscall"

	"github.com/qiyuanhuakai/deziroslides/internal/progress"
)

func cliContext(notify bool) (context.Context, context.CancelFunc) {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	if notify {
		out := json.NewEncoder(os.Stderr)
		ctx = progress.With(ctx, func(phase string, done, total int) {
			_ = out.Encode(O{"event": "progress", "phase": phase, "done": done, "total": total})
		})
	}
	return ctx, cancel
}
