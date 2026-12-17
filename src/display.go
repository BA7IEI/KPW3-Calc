package main

// Display is the panel: a strided 8bpp grey framebuffer plus the e-ink update
// path. Two implementations exist -- the real framebuffer (device build) and an
// in-memory simulator (host build) that can also dump PNGs, so layout and
// refresh logic can be verified without hardware.
type Display interface {
	Geometry() (w, h, stride int)
	Raw() []byte
	Blit(s *Surface, r Rect)
	Update(r Rect, waveform string, full bool) error
	WaveformIndex(name string) uint32
	Describe() string
	Close() error
}

// Snapshotter is implemented by displays that can dump what they are showing.
// Only the simulator implements it; the app type-asserts and skips if absent.
type Snapshotter interface {
	SnapshotPNG(path string) error
	UpdateMapPNG(path string) error
	UpdateLog() []string
}

// Seeder is implemented by displays that can start from a picture of the
// shelf. Only the simulator implements it: it is how the snapshot check and
// the restore-on-exit path get exercised without hardware.
type Seeder interface {
	SeedHome()
}
