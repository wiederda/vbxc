//go:build !windows && !linux && (!vbx_trim || vbxns_debug)

package stdlib

func processCPUTime() float64 { return 0 }
