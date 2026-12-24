package analyze

import (
	"strings"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/report"
)

// cacheWrites is the window's cache-write volume and the reads it is compared against, both over
// the sources that record a write. A source that publishes reads and no write counter would
// otherwise put its reads on one side only, and hide writes nobody else read back.
type cacheWrites struct {
	read, write int64
	recorded    bool
	// silent names the window's sources left out for recording no cache write.
	silent []string
}

func readCacheWrites(in *Input) cacheWrites {
	capable := report.UsageAnswering(in.Usage, parser.SignalTokensCacheWrite)
	w := cacheWrites{
		recorded: len(capable) > 0,
		silent: toolsWhere(tokensByTool(in.Usage), func(tool string) bool {
			return !parser.Answers(tool, parser.SignalTokensCacheWrite)
		}),
	}
	for i := range capable {
		w.read += capable[i].CacheRead
		w.write += capable[i].CacheWrite
	}
	return w
}

// outweighReads reports whether more was written to cache than read back from it: paying to
// cache context that is not (yet) being reused. Never true where no write is recorded.
func (w *cacheWrites) outweighReads() bool { return w.recorded && w.write > w.read }

func (w *cacheWrites) figure() Figure {
	f := Figure{Label: "cache writes", Value: "—", Note: "no source here records them"}
	if !w.recorded {
		return f
	}
	f.Value, f.Note = humanize.Count(w.write), ""
	if w.outweighReads() {
		f.Note = "written more than reused"
	}
	return f
}

// caveats names the sources whose silence the write figure leaves out.
func (w *cacheWrites) caveats() []string {
	if len(w.silent) == 0 {
		return nil
	}
	silent := strings.Join(w.silent, ", ")
	if !w.recorded {
		return []string{"No source in this window (" + silent + ") records cache writes, so writes are not compared with reads."}
	}
	return []string{"The write count and both sides of the comparison with reads exclude " + silent + " (no cache writes recorded)."}
}
