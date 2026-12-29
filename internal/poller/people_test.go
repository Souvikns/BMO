package poller

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestSyncTrackRecordsFetchesOnlyWhatsMissingOrOld(t *testing.T) {
	ctx := context.Background()
	p, st, src := triageSetup(t, TriageConfig{}, twoPass(quickReply))
	clock := p.clock.(*fakeClock)
	_ = st.SaveTrackRecord(ctx, "fresh", 3, clock.now.Add(-time.Hour))
	_ = st.SaveTrackRecord(ctx, "old", 3, clock.now.Add(-48*time.Hour))

	done := make(chan struct{})
	go func() {
		p.SyncTrackRecords(ctx, []string{"fresh", "lee", "old"})
		close(done)
	}()
	waitFor(t, func() bool { return clock.waits.Load() == 1 }) // spaced out between searches
	clock.fire <- clock.now
	<-done

	src.mu.Lock()
	searched := slices.Clone(src.searched)
	src.mu.Unlock()
	if !slices.Equal(searched, []string{"lee", "old"}) {
		t.Errorf("searched %v", searched)
	}
	if got, _ := st.TrackRecords(ctx); got["lee"].Merged != 3 || got["old"].Merged != 3 || !got["old"].FetchedAt.Equal(clock.now) {
		t.Errorf("records = %+v", got)
	}
}
