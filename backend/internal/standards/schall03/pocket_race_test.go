//go:build race

package schall03

// raceDetector reports whether the tests run under the race detector, which
// slows some code many times more than other: a test that times one against
// the other says nothing there.
const raceDetector = true
