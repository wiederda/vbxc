//go:build !vbx_trim || vbxns_export

package stdlib

import "strings"

func ensureUTF8(b []byte) []byte { return []byte(strings.ToValidUTF8(string(b), "\uFFFD")) }
