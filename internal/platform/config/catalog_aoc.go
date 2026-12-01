package config

// Keys for `orb aoc`.
const (
	KeyAOCSession = "aoc.session"
	KeyAOCYear    = "aoc.year"
	KeyAOCDay     = "aoc.day"
)

const aocOwner = "app.aoc"

var (
	// AOCSessionKey is the session cookie of an Advent of Code login. A secret, so
	// it has no flag.
	AOCSessionKey = KeyDef{
		Key: KeyAOCSession,
		Description: "The session cookie of your Advent of Code login, which puzzle inputs " +
			"are downloaded with",
		Default:     "",
		Owner:       aocOwner,
		Secret:      true,
		FallbackEnv: "AOC_SESSION",
	}
	AOCYearKey = KeyDef{
		Key:      KeyAOCYear,
		FlagName: "year",
		Description: "The year of the Advent of Code event; 0 for this December's, " +
			"or last December's before the next starts",
		Default: 0,
		Owner:   aocOwner,
	}
	AOCDayKey = KeyDef{
		Key:         KeyAOCDay,
		FlagName:    "day",
		Description: "The day of the puzzle; 0 for today's, during the event",
		Default:     0,
		Owner:       aocOwner,
	}
)

func aocKeys() []KeyDef {
	return []KeyDef{AOCSessionKey, AOCYearKey, AOCDayKey}
}
