//go:build !windows

package service

import "errors"

// FailGuard ist nur unter Windows verfügbar.
func FailGuard(string) (string, error) {
	return "", errors.New("der Fehlstartschutz ist nur unter Windows verfügbar")
}
