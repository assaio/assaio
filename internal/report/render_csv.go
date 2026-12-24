package report

import (
	"encoding/csv"
	"io"
	"strconv"
)

// RenderCSV writes rows to w as CSV with a header row. The three annotation columns are
// part of the fixed shape rather than added per dimension: `--by task|outcome|difficulty`
// stamps the group key into one of them and leaves every other identity column empty, so a
// header without them emitted rows nothing could tell apart. The columns from cache_write_1h on are
// appended last so a consumer reading columns by position keeps working; a token counter is empty
// when no source behind the row keeps it, as cost is when unpriced.
func RenderCSV(w io.Writer, rows []Row) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"day", "tool", "model", "project", "entrypoint", "member", "granularity",
		"task", "outcome", "difficulty", "in", "out",
		"cache_read", "cache_write", "reasoning", "cache_eff", "cost", "priced", "has_unpriced", "tokened",
		"cache_write_1h", "cache_write_tiered", "out_reasoning_counted",
	})
	for i := range rows {
		r := &rows[i]
		cost := ""
		if r.Priced {
			cost = strconv.FormatFloat(*r.Cost, 'f', 6, 64)
		}
		cacheEffStr := ""
		if r.CacheEff != nil {
			cacheEffStr = strconv.FormatFloat(*r.CacheEff, 'f', 6, 64)
		}
		_ = cw.Write([]string{
			r.Day, r.Tool, r.Model, r.Project, r.Entrypoint, r.Member, r.Granularity,
			r.Task, r.Outcome, r.Difficulty,
			recordedCSV(r.InRecorded), recordedCSV(r.OutRecorded),
			recordedCSV(r.CacheReadRecorded), recordedCSV(r.CacheWriteRecorded),
			recordedCSV(r.Reasoning), cacheEffStr,
			cost, strconv.FormatBool(r.Priced), strconv.FormatBool(r.HasUnpriced), strconv.FormatBool(r.Tokened),
			recordedCSV(r.CacheWrite1h), strconv.FormatInt(r.CacheWriteTiered, 10),
			strconv.FormatInt(r.OutReasoningCounted, 10),
		})
	}
	cw.Flush()
	return cw.Error()
}
