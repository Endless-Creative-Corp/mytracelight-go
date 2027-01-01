package rasp

import (
	"strings"
	"testing"
	"time"
)

// A 64 KiB value must not cost quadratic time.
func TestDetectorsAreLinear(t *testing.T) {
	a := New(Config{})
	for _, unit := range []string{
		";curl -", ";curl - ", ";curl -a ", ";wget -a;", "<a", "<a on", "{{", "{{*", "${", "${${", "<%", "<!entity ", "'or((", "a' ) ;",
		"srcdoc=", "sleep(1", "&#", "/*!1", "/*", "/*a", "/*a*/", "%2", "(", "'",
	} {
		value := strings.Repeat(unit, 64<<10/len(unit))
		best := time.Hour
		for range 3 { // the fastest run, so that a busy machine does not fail the test
			start := time.Now()
			hitsFor(t, a, LocationForm, value)
			best = min(best, time.Since(start))
		}
		t.Logf("%q: %v", unit, best)
		if best > 200*time.Millisecond {
			t.Errorf("%q: %v", unit, best)
		}
	}
}
