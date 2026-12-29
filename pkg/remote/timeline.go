package remote

import (
	"context"
	"math"
	"sync"

	"frog-cast/pkg/ffmpeg"
	"frog-cast/pkg/logger"
	"frog-cast/pkg/mpegts"
)

// Timeline is where a track's segments start, in seconds.
type Timeline struct {
	Starts []float64
	// Measured is whether Starts are on the media's own clock; otherwise they
	// count from the first segment by the declared durations.
	Measured bool
}

// MeasureTimeline places every segment of the track by its media. The first,
// middle and last segments are downloaded to be measured, along with those
// already downloaded; between two measured segments every declared duration is
// taken to be off by the same amount, as rounding makes it.
func (this *TrackManager) MeasureTimeline(ctx context.Context) Timeline {
	declared := make([]float64, len(this.Manifest.Segments))
	for index := 1; index < len(declared); index++ {
		declared[index] = declared[index-1] + this.Manifest.Segments[index-1].Duration
	}
	if !this.Cache || len(declared) == 0 {
		return Timeline{Starts: declared}
	}

	last := len(declared) - 1
	probes := []int{0, last / 2, last}
	var downloads sync.WaitGroup
	for _, index := range probes {
		downloads.Go(func() {
			if _, err := this.GetSegment(ctx, index); err != nil {
				logger.Logger.Warn("Segment not measured", "type", this.TrackType, "segment", index, "error", err)
			}
		})
	}
	downloads.Wait()

	measured := map[int]float64{}
	for _, index := range this.measurable(probes) {
		start, err := this.segmentStart(index)
		if err != nil {
			logger.Logger.Warn("Segment start unreadable", "type", this.TrackType, "segment", index, "error", err)
			if index == 0 {
				break
			}
			continue
		}
		measured[index] = start
	}
	if _, ok := measured[0]; !ok {
		return Timeline{Starts: declared}
	}
	return Timeline{Starts: placeSegments(declared, measured), Measured: true}
}

// measurable is the downloaded segments to measure, in order: all of a transport
// stream's, whose timestamps are cheap to read, or else only the probes.
func (this *TrackManager) measurable(probes []int) []int {
	this.fetchMu.Lock()
	defer this.fetchMu.Unlock()
	var indexes []int
	for index, downloaded := range this.DownloadedSegments {
		isProbe := index == probes[0] || index == probes[1] || index == probes[2]
		if downloaded && (isProbe || this.Manifest.Map == nil) {
			indexes = append(indexes, index)
		}
	}
	return indexes
}

// segmentStart is the media start time of a downloaded segment.
func (this *TrackManager) segmentStart(index int) (float64, error) {
	path := getSegmentPath(this.Folder, index)
	if this.Manifest.Map != nil {
		return ffmpeg.GetStartTime(path)
	}
	return mpegts.StartTime(path)
}

// placeSegments moves each declared start to the media's clock. measured holds
// the first segment. A measured start far from what was declared is on another
// clock (a spliced advert, a timestamp wrap) and is left out.
func placeSegments(declared []float64, measured map[int]float64) []float64 {
	starts := make([]float64, len(declared))
	previous, shift := 0, measured[0]
	starts[0] = measured[0]
	for index := 1; index < len(declared); index++ {
		starts[index] = declared[index] + shift
		start, ok := measured[index]
		if !ok {
			continue
		}
		slip := start - starts[index]
		if math.Abs(slip) > 1+0.1*(declared[index]-declared[previous]) {
			continue
		}
		for between := previous + 1; between <= index; between++ {
			starts[between] += slip * float64(between-previous) / float64(index-previous)
		}
		previous, shift = index, start-declared[index]
	}
	return starts
}
