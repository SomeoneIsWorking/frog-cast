package stream

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"frog-cast/pkg/hls"
	"frog-cast/pkg/mix"
	"frog-cast/pkg/options"
	"frog-cast/pkg/remote"
)

// maxOffset is how far sound may sit from its picture: the 45 ms by which
// ITU-R BT.1359 says viewers start to notice early sound.
const maxOffset = 0.045

const filmSeconds = 32

func run(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-hide_banner", "-nostdin", "-v", "error", "-y"}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, stderr.String())
	}
	return stdout.String()
}

// film makes a clip whose picture flashes and whose sound beeps together for
// 100 ms in the middle of every second.
func film(t *testing.T, fps string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "film.mkv")
	run(t,
		"-f", "lavfi", "-i", fmt.Sprintf("color=black:s=64x64:r=%s:d=%d,drawbox=c=white:t=fill:enable='between(mod(t,1),0.4999,0.5999)'", fps, filmSeconds),
		"-f", "lavfi", "-i", fmt.Sprintf("aevalsrc='sin(2*PI*1000*t)*between(mod(t,1),0.5,0.6)':s=48000:d=%d", filmSeconds),
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "48", "-c:a", "aac", path)
	return path
}

var (
	frameTime  = regexp.MustCompile(`pts_time:([-\d.]+)`)
	frameValue = regexp.MustCompile(`^lavfi\..*=(\S+)$`)
)

// onsets are the times in path, on its own clock, at which filter's metadata
// value rises above threshold, and the time of its first frame.
func onsets(t *testing.T, path, kind, filter, key string, threshold float64) (found []float64, start float64) {
	t.Helper()
	selector, flag, printer := "0:v", "-vf", "metadata"
	if kind == "audio" {
		selector, flag, printer = "0:a", "-af", "ametadata"
	}
	out := run(t, "-copyts", "-i", path, "-map", selector,
		flag, fmt.Sprintf("%s,%s=print:key=%s:file=-", filter, printer, key), "-f", "null", os.DevNull)
	at, above := 0.0, true
	start = math.Inf(1)
	for _, line := range strings.Split(out, "\n") {
		if m := frameTime.FindStringSubmatch(line); m != nil {
			at, _ = strconv.ParseFloat(m[1], 64)
			start = min(start, at)
		} else if m := frameValue.FindStringSubmatch(line); m != nil {
			value, err := strconv.ParseFloat(m[1], 64)
			if err != nil {
				value = math.Inf(-1)
			}
			if value > threshold && !above {
				found = append(found, at)
			}
			above = value > threshold
		}
	}
	return found, start
}

// measure returns the onsets in a file and the time of its first frame.
type measure func(t *testing.T, path string) ([]float64, float64)

func flashes(t *testing.T, path string) ([]float64, float64) {
	return onsets(t, path, "video", "signalstats", "lavfi.signalstats.YAVG", 120)
}

func beeps(t *testing.T, path string) ([]float64, float64) {
	return onsets(t, path, "audio", "asetnsamples=48,astats=metadata=1:reset=1", "lavfi.astats.Overall.RMS_level", -20)
}

// received plays trackType's segments as the receiver does: the playlist is
// read once, before any of them, and each segment is put where the playlist
// places it. They are asked for last to first, so each is reached by a seek.
// It returns when each onset of each measure shows or sounds.
func received(t *testing.T, handler StreamHandler, playlist, trackType string, measures ...measure) [][]float64 {
	t.Helper()
	track, err := hls.ParseTrackPlaylist(withDatesInSegments(playlist))
	if err != nil {
		t.Fatal(err)
	}
	times := make([][]float64, len(measures))
	for index := len(track.Segments) - 1; index >= 0; index-- {
		placed, err := time.Parse(time.RFC3339Nano, track.Segments[index].ProgramDateTime)
		if err != nil {
			t.Fatal(err)
		}
		served, err := handler.ServeSegment(context.Background(), trackType, index)
		if err != nil {
			t.Fatal(err)
		}
		path := fileOf(t, served)
		found := make([][]float64, len(measures))
		start := math.Inf(1)
		for i, measure := range measures {
			var first float64
			found[i], first = measure(t, path)
			start = min(start, first)
		}
		for i := range measures {
			for _, onset := range found[i] {
				times[i] = append(times[i], float64(placed.UnixNano())/1e9+onset-start)
			}
		}
	}
	for i := range times {
		slices.Sort(times[i])
	}
	return times
}

// withDatesInSegments moves each date-time after its EXTINF, where the parser reads it.
func withDatesInSegments(playlist string) string {
	return regexp.MustCompile(`(?m)^(#EXT-X-PROGRAM-DATE-TIME:.*)\n(#EXTINF:.*)$`).ReplaceAllString(playlist, "$2\n$1")
}

func fileOf(t *testing.T, media *mix.FileOrBuffer) string {
	t.Helper()
	if !media.IsBuffer {
		return media.FilePath
	}
	path := filepath.Join(t.TempDir(), "segment.ts")
	if err := os.WriteFile(path, media.Buffer, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// assertInSync pairs every flash with its beep and compares their distance
// with the one in the source film, whose flash waits for the next frame.
func assertInSync(t *testing.T, source string, flash, beep []float64) {
	t.Helper()
	sourceFlash, _ := flashes(t, source)
	sourceBeep, _ := beeps(t, source)
	if len(sourceFlash) != filmSeconds || len(sourceBeep) != filmSeconds {
		t.Fatalf("source has %d flashes and %d beeps, want %d", len(sourceFlash), len(sourceBeep), filmSeconds)
	}
	if len(flash) != filmSeconds || len(beep) != filmSeconds {
		t.Fatalf("%d flashes and %d beeps served, want %d", len(flash), len(beep), filmSeconds)
	}
	worst := 0.0
	for i := range flash {
		offset := (beep[i] - flash[i]) - (sourceBeep[i] - sourceFlash[i])
		if math.Abs(offset) > math.Abs(worst) {
			worst = offset
		}
	}
	t.Logf("%d flashes, sound at most %+.0f ms from its picture", len(flash), worst*1000)
	if math.Abs(worst) > maxOffset {
		t.Errorf("sound is %+.0f ms from its picture, want at most %.0f ms", worst*1000, maxOffset*1000)
	}
}

var frameRates = []string{"24000/1001", "25", "30000/1001", "60"}

// cacheInTempDir keeps a test's films out of the user's cache.
func cacheInTempDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
}

func TestLocalFilmStaysInSync(t *testing.T) {
	for _, fps := range frameRates {
		t.Run(strings.ReplaceAll(fps, "/", ":"), func(t *testing.T) {
			cacheInTempDir(t)
			source := film(t, fps)
			handler := NewLocalHandler(source, options.StreamOptions{Subtitle: options.SubtitleCastOptions{Path: "none"}})
			playlist, err := handler.ServeTrackPlaylist(context.Background(), "video")
			if err != nil {
				t.Fatal(err)
			}
			times := received(t, handler, playlist, "video", flashes, beeps)
			assertInSync(t, source, times[0], times[1])
		})
	}
}

// site serves source as an HLS film with separate sound and picture, whose
// video playlist declares every segment short of its media by shortfall seconds.
func site(t *testing.T, source, segmentType string, shortfall float64) *url.URL {
	t.Helper()
	dir := t.TempDir()
	for kind, args := range map[string][]string{"video": {"-map", "0:v"}, "audio": {"-map", "0:a"}} {
		args = append([]string{"-i", source}, args...)
		args = append(args, "-c", "copy",
			// Off zero, or the muxer moves the sound's negative first timestamp and not the picture's.
			"-output_ts_offset", "10", "-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod",
			"-hls_segment_type", segmentType, "-hls_fmp4_init_filename", kind+"_init.mp4",
			"-hls_segment_filename", filepath.Join(dir, kind+"_%d.seg"), filepath.Join(dir, kind+".m3u8"))
		run(t, args...)
	}
	path := filepath.Join(dir, "video.m3u8")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	extinf := regexp.MustCompile(`#EXTINF:([\d.]+)`)
	data = extinf.ReplaceAllFunc(data, func(line []byte) []byte {
		seconds, _ := strconv.ParseFloat(string(extinf.FindSubmatch(line)[1]), 64)
		return fmt.Appendf(nil, "#EXTINF:%.6f", seconds-shortfall)
	})
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL + "/film.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	return base
}

func TestFreshRemoteFilmStaysInSync(t *testing.T) {
	for _, segmentType := range []string{"mpegts", "fmp4"} {
		for _, fps := range frameRates {
			t.Run(segmentType+" "+strings.ReplaceAll(fps, "/", ":"), func(t *testing.T) {
				cacheInTempDir(t)
				source := film(t, fps)
				base := site(t, source, segmentType, 0.1)
				video, audio := &url.URL{Path: "video.m3u8"}, &url.URL{Path: "audio.m3u8"}
				media := remote.NewMediaManager(base.String(), t.TempDir(), "film", base, &hls.ManifestPlaylist{
					VideoTracks: []hls.VideoTrack{{URI: video}},
					AudioTracks: []hls.AudioTrack{{URI: audio}},
				}, &remote.FileDownloader{}, true)
				handler, err := NewRemoteHandler(context.Background(), media,
					options.StreamOptions{Subtitle: options.SubtitleCastOptions{Path: "none"}}, "")
				if err != nil {
					t.Fatal(err)
				}
				playlists := map[string]string{}
				for _, kind := range []string{"video", "audio"} {
					if playlists[kind], err = handler.ServeTrackPlaylist(context.Background(), kind); err != nil {
						t.Fatal(err)
					}
				}
				assertInSync(t, source,
					received(t, handler, playlists["video"], "video", flashes)[0],
					received(t, handler, playlists["audio"], "audio", beeps)[0])
			})
		}
	}
}
