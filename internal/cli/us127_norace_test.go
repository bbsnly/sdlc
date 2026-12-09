//go:build !race

package cli

// us127Race is whether the race detector is built in, under which AC-8's
// allocation figures are not the code's (us127_trace_test.go).
const us127Race = false
