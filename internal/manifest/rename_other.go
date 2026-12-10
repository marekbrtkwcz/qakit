//go:build !windows

package manifest

func transientRenameError(error) bool { return false }
