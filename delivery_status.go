package main

import (
	"context"
	"errors"
	"sync"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/progress"
)

// Only desktop deliveries own this state. A renderer started by an agent
// cannot cancel the author's job or reveal an arbitrary filesystem path.
type deliveryStatus struct {
	mu          sync.Mutex
	cancel      context.CancelFunc
	path        string
	done, total int
	phase       string
}

func (s *deliveryStatus) start() (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return nil, nil, errors.New("DELIVERY_BUSY")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.done, s.total, s.cancel, s.path, s.phase = 0, 0, cancel, "", "exporting"
	return progress.With(ctx, func(phase string, n, total int) {
			s.mu.Lock()
			s.phase, s.done, s.total = phase, n, total
			s.mu.Unlock()
		}), func() {
			cancel()
			s.mu.Lock()
			s.cancel = nil
			s.mu.Unlock()
		}, nil
}
func progressDelivery(ctx context.Context, phase string, n, total int) {
	progress.Report(ctx, phase, n, total)
}
func (b *editorServices) DeliveryProgress() O { return b.h.exportStatus.status() }
func (b *editorServices) VisualProgress() O   { return b.h.visualStatus.status() }
func (b *editorServices) CancelVisual()       { b.h.visualStatus.stop() }
func (s *deliveryStatus) status() O {
	s.mu.Lock()
	defer s.mu.Unlock()
	return O{"done": s.done, "total": s.total, "phase": s.phase, "active": s.cancel != nil}
}
func (b *editorServices) CancelDelivery() { b.h.exportStatus.stop() }
func (s *deliveryStatus) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}
func (b *editorServices) RevealDelivery() {
	s := &b.h.exportStatus
	s.mu.Lock()
	path := s.path
	s.mu.Unlock()
	if path != "" {
		mygo.RunOnMain(func() { mygo.Shell.ShowItemInFolder(path) })
	}
}
