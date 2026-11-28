package debugger

import (
	"bytes"
	"runtime"
	"strconv"
)

// goid returns the id of the calling goroutine, or 0 if it cannot tell. The
// runtime has no call for it, and the engine uses it on its slow paths only, to
// detect a method called from the goroutine it would wait for (ErrReentrant): it
// costs a call of runtime.Stack, about a microsecond, and it is made when a stop
// is established, and by the methods that wait, while a stop is in place. A
// failure to parse the id gives 0, which never matches, so the worst outcome is a
// deadlock that was not detected.
func goid() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	s := buf[:n]

	// The first line is "goroutine <id> [running]:".
	const prefix = "goroutine "
	if !bytes.HasPrefix(s, []byte(prefix)) {
		return 0
	}
	s = s[len(prefix):]
	end := bytes.IndexByte(s, ' ')
	if end < 0 {
		return 0
	}
	id, err := strconv.ParseUint(string(s[:end]), 10, 64)
	if err != nil {
		return 0
	}
	return id
}
