package graphics

// Frame carries observations for one window draw. All CPU durations are in
// microseconds. A DXGI refresh sample describes the most recently reported
// flip, which can be older than the current submission. Never combine them
// into a latency unless their identities and clocks have been matched.
type Frame struct {
	Mode, Backend, Device, Preferred, Selection, Fallback    string
	Hardware, OSOverride, RankAvailable, Submitted, Deferred bool
	Budget, Free, DesktopPixels                              uint64
	SpillPaths, SpillPixels                                  uint64
	SpillUS, FinishSpillsUS, SubmitUS                        int64
	PresentUS, UploadBytes, UploadUS                         int64
	PresentCalled, OutputKnown, CrossAdapter                 bool
	SubmittedID, FlipID, FlipRefresh, SyncRefresh            uint32
	SyncQPC, Frequency                                       int64
}
