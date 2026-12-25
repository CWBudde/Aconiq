package modules

import (
	"strings"
)

// leftOutSourcesListed is how many left-out source ids a run log names.
const leftOutSourcesListed = 20

// logSchall03LeftOutSources records the other standards' sources a rail run
// left out; nothing when there are none.
func logSchall03LeftOutSources(log Log, ids []string) {
	logLeftOutSources(log, "schall03_left_out_sources", ids)
}

// logLeftOutSources records, under key, the sources a run left out as
// another standard's, naming the first leftOutSourcesListed of them; nothing
// when there are none.
func logLeftOutSources(log Log, key string, ids []string) {
	if len(ids) == 0 {
		return
	}

	listed := ids
	suffix := ""

	if len(listed) > leftOutSourcesListed {
		listed = listed[:leftOutSourcesListed]
		suffix = ",…"
	}

	log.Addf("%s=%d ids=%s%s", key, len(ids), strings.Join(listed, ","), suffix)
}
