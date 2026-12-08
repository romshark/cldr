//go:build race

package translit

// race is set if the race detector is on, with which sync.Pool drops items
// at random.
const race = true
