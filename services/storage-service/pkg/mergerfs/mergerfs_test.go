package mergerfs

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestParseBranches(t *testing.T) {
	// 2.33 and later add a mode, and sometimes a minfreespace, to each branch.
	assert.DeepEqual(t, parseBranches("/var/lib/6dainas-os/files=RW:/media/A b=NC,1M:/media/x=y=RO"),
		[]string{"/var/lib/6dainas-os/files", "/media/A b", "/media/x=y"})
	assert.DeepEqual(t, parseBranches("/media/a:/media/b"), []string{"/media/a", "/media/b"})
	assert.DeepEqual(t, parseBranches(""), []string{})
}

func TestIsMountedOnAPlainDirectory(t *testing.T) {
	assert.Assert(t, !IsMounted(t.TempDir()))
}
