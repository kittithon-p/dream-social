package media

import "time"

// ErrInterrupted lets the external tests stand in for a killed ffmpeg.
var ErrInterrupted = errInterrupted

// SetClock lets the external tests move the service clock.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// OnDecode is called while a picture is being processed.
func (s *Service) OnDecode(f func() (done func())) { s.decoding = f }

// Shrink is shrink.
var Shrink = shrink

// MovieForTests is the box structure of a video of the given stored size, for tests outside the package.
func MovieForTests(w, h uint32) []byte { return movie(w, h, 0x00010000, 0, 0, 0x00010000) }
