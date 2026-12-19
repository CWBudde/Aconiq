package cli

// logRLS19LeftOutSources records the rail sources a road run left out
// (roadrail.RLS19LeftOut); nothing when there are none.
func logRLS19LeftOutSources(log *runLog, ids []string) {
	logLeftOutSources(log, "rls19_left_out_sources", ids)
}
