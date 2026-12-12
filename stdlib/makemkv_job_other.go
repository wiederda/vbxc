//go:build !windows && (!vbx_trim || vbxns_makemkv)

package stdlib

import "os/exec"

func makeMKVInitJob()                {}
func makeMKVAttachJob(cmd *exec.Cmd) {}
