package service

import (
	"regexp"
	"testing"
)

// Compose's rule for project names (loader.InvalidProjectNameErr).
var validProjectName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// random.Name's second half comes from 273 names, four of them accented
// ("joão"), so an unnamed app failed to load about once in 70
// (TestNameAndTitle was flaky). 2000 draws all miss them with odds of ~1e-13.
func TestRandomProjectNameIsValid(t *testing.T) {
	for i := 0; i < 2000; i++ {
		if name := randomProjectName(); !validProjectName.MatchString(name) {
			t.Fatalf("randomProjectName() = %q, not a valid compose project name", name)
		}
	}
}
