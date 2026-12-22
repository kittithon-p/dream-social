package media

import "time"

// ErrInterrupted lets the external tests stand in for a killed ffmpeg.
var ErrInterrupted = errInterrupted

// SetClock lets the external tests move the service clock.
func (s *Service) SetClock(now func() time.Time) { s.now = now }
