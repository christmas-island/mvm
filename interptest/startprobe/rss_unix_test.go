//go:build darwin || linux

package startprobe

import (
	"os"
	"runtime"
	"syscall"
)

// maxRSS returns the peak resident set of a finished process in bytes.
func maxRSS(p *os.ProcessState) uint64 {
	ru, ok := p.SysUsage().(*syscall.Rusage)
	if !ok {
		return 0
	}
	if runtime.GOOS == "linux" {
		return uint64(ru.Maxrss) << 10
	}
	return uint64(ru.Maxrss)
}
