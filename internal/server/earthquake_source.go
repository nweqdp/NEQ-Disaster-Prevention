package server

import (
	"adm1warning/internal/jma"
	"context"
	"errors"
	"time"
)

// Earthquake catch-up has its own cursor and worker, so a weather backlog
// cannot block earthquake delivery. Both workers share the provider lifecycle.
func runEarthquakeSource(ctx context.Context, feed *jma.EarthquakeFeed, source, key string, status ...func(string, string)) {
	useDMDATA := source == "dmdata"
	if useDMDATA {
		feed.SetSource("dmdata")
	} else {
		feed.SetSource("p2pquake")
	}
	dmdata := &jma.DMDATA{Key: key, Earthquakes: feed}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		pollCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		var err error
		delay := 5 * time.Second
		if useDMDATA {
			err = dmdata.Poll(pollCtx)
		} else {
			err = feed.PollP2P(pollCtx)
		}
		cancel()
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, jma.ErrCatchUpPending) {
			delay = time.Second
		} else {
			feed.Check(err)
		}
		if useDMDATA && err == nil && dmdata.NextDelay > delay {
			delay = dmdata.NextDelay
		}
		if len(status) > 0 {
			if errors.Is(err, jma.ErrCatchUpPending) {
				status[0]("catchup", "")
			} else if err != nil {
				status[0]("error", err.Error())
			} else {
				status[0]("active", "")
			}
		}
		timer.Reset(delay)
	}
}
