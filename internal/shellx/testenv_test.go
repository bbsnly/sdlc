package shellx

import (
	"fmt"
	"os"
	"testing"

	"github.com/bbsnly/sdlc/internal/testenv"
)

// TestMain runs the tests in the environment testenv gives them, unless this
// is the child an interrupt row started (irChildVar): the child does its one
// thing and exits with the status it is asked about, before testenv takes the
// variables away.
func TestMain(m *testing.M) {
	if os.Getenv(irChildVar) != "" {
		if irChild == nil {
			fmt.Fprintln(os.Stderr, "this test binary was built without the interrupt row's child")
			os.Exit(3)
		}
		os.Exit(irChild())
	}
	os.Exit(testenv.Run(m))
}
