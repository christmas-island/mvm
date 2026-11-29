//go:build !darwin && !linux && !wasm

package startprobe

import "os"

func maxRSS(*os.ProcessState) uint64 { return 0 }
