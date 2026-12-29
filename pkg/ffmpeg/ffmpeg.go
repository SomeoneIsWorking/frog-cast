package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"frog-cast/pkg/hls"
	"frog-cast/pkg/logger"
	"frog-cast/pkg/mix"

	"github.com/pkg/errors"
)

// TranscodeOptions contains options for transcoding
type TranscodeOptions struct {
	StartTime      float64
	Duration       int
	Bitrate        string
	MaxOutputWidth int
	Subtitle       *SubtitleTranscodeOptions
}

type SubtitleTranscodeOptions struct {
	Path     string
	FontSize int
	Bold     bool
	Italic   bool
}

// TranscodeSegment transcodes a segment with optional 100ms wait to avoid wasted work during rapid seeking
func TranscodeSegment(ctx context.Context, input *mix.FileOrBuffer, target *mix.TargetFileOrBuffer, opts *TranscodeOptions) (*mix.FileOrBuffer, error) {
	// Build ffmpeg arguments
	args, err := buildTranscodeArgs(input, target, opts)
	if err != nil {
		return nil, err
	}

	// log the call
	fmt.Printf(">>>> ffmpeg %s\n\n", strings.Join(args, " "))
	initPaths(false)
	return ffmpeg(ctx, input, target, args)
}

func ffmpeg(ctx context.Context, input *mix.FileOrBuffer, output *mix.TargetFileOrBuffer, args []string) (*mix.FileOrBuffer, error) {
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if input.IsBuffer {
		cmd.Stdin = bytes.NewReader(input.Buffer)
	}

	outputData, err := cmd.Output()
	if err != nil {
		if !output.IsBuffer {
			os.Remove(output.FilePath)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		fmt.Println(stderr.String())
		return nil, errors.Wrapf(err, "%s", stderr.String())
	}

	if output.IsBuffer {
		return mix.Buffer(outputData), nil
	} else {
		return output.ToOutput(), nil
	}
}

// buildTranscodeArgs builds ffmpeg arguments based on options
func buildTranscodeArgs(input *mix.FileOrBuffer, output *mix.TargetFileOrBuffer, opts *TranscodeOptions) ([]string, error) {
	args := []string{"-y"}

	// Local playback transcodes fixed-duration segments on demand (Duration > 0),
	// so each segment is an independent encode that must be placed on an exact
	// timeline grid. Remote playback proxies whole source segments (Duration == 0)
	// and must preserve their original timestamps.
	segmented := opts.Duration > 0

	if opts.StartTime > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.2f", opts.StartTime))
	}
	if opts.Duration > 0 {
		args = append(args, "-t", fmt.Sprintf("%d", opts.Duration))
	}

	// Input file
	args = append(args, "-i", input.ToPipe())

	args = append(args, videoEncoderArgs()...)
	args = append(args,
		"-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-b:a", "96k",
		"-ac", "2",
		"-f", "mpegts",
	)

	if segmented {
		// Reset each segment's timestamps to a local zero and re-anchor it at its
		// exact start on the global timeline. This keeps audio and video starting
		// together on every segment boundary; the previous "-copyts" approach let
		// the video snap to keyframes while audio stayed grid-aligned, so the A/V
		// offset drifted segment to segment and accumulated into audible audio
		// desync over time. Input seeking stays frame-accurate via -accurate_seek
		// (default), so this does not hurt transcoding performance.
		args = append(args,
			"-output_ts_offset", fmt.Sprintf("%.2f", opts.StartTime),
			"-muxpreload", "0",
			"-muxdelay", "0",
		)
	} else {
		// Remote: keep the source segment's original timestamps untouched.
		args = append(args, "-copyts")
	}

	if opts.Bitrate != "" {
		args = append(args, "-b:v", opts.Bitrate)
	}

	var filterStr []string

	if opts.MaxOutputWidth > 0 {
		filterStr = append(filterStr, fmt.Sprintf("scale='min(%d,iw)':'-2':'force_original_aspect_ratio=decrease'", opts.MaxOutputWidth))
	}

	if opts.Subtitle != nil {
		filterStr = append(filterStr, buildSubtitleFilter(opts.Subtitle))
	}

	if len(filterStr) > 0 {
		args = append(args, "-vf", strings.Join(filterStr, ","))
	}

	// Output file
	return append(args, output.ToPipe()), nil
}

// videoEncoderArgs picks the H.264 encoder for this platform. VideoToolbox is
// macOS-only; elsewhere (e.g. the Linux library host) it doesn't exist and
// every transcode would fail, so fall back to software x264, which at
// veryfast encodes 1080p several times faster than real time.
func videoEncoderArgs() []string {
	if runtime.GOOS == "darwin" {
		return []string{"-c:v", "h264_videotoolbox"}
	}
	return []string{"-c:v", "libx264", "-preset", "veryfast"}
}

// buildSubtitleFilter builds the subtitle filter string for ffmpeg
func buildSubtitleFilter(subtitle *SubtitleTranscodeOptions) string {
	style := fmt.Sprintf("FontSize=%d", subtitle.FontSize)
	if subtitle.Bold {
		style += ",Bold=1"
	}
	if subtitle.Italic {
		style += ",Italic=1"
	}
	return fmt.Sprintf("subtitles='%s':force_style='%s'", subtitle.Path, style)
}

// GetVideoDuration gets the duration of a video file using ffprobe
func GetVideoDuration(videoPath string) (float64, error) {
	return probeSeconds(videoPath, "duration")
}

// GetStartTime is the earliest presentation time in a media file, in seconds.
func GetStartTime(path string) (float64, error) {
	return probeSeconds(path, "start_time")
}

// probeSeconds reads one of ffprobe's format entries that is a time.
func probeSeconds(path, entry string) (float64, error) {
	initPaths(false)
	cmd := exec.Command(ffprobePath,
		"-v", "error",
		"-show_entries", "format="+entry,
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)

	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return 0, fmt.Errorf("ffprobe failed: %w", err)
	}

	var seconds float64
	_, err = fmt.Sscanf(strings.TrimSpace(out.String()), "%f", &seconds)
	if err != nil {
		return 0, fmt.Errorf("failed to parse %s: %w", entry, err)
	}

	return seconds, nil
}

func ExportEmbeddedSubtitles(videoPath string) error {
	if strings.HasPrefix(videoPath, "http://") || strings.HasPrefix(videoPath, "https://") {
		return fmt.Errorf("cannot export subtitles from remote URLs")
	}

	trackInfo, err := GetMediaTrackInfo(videoPath)
	if err != nil {
		return fmt.Errorf("failed to get track info: %w", err)
	}

	if len(trackInfo.SubtitleTracks) == 0 {
		return fmt.Errorf("no embedded subtitles found")
	}

	baseDir := filepath.Dir(videoPath)
	baseName := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))
	subtitleDir := filepath.Join(baseDir, baseName)

	// Create subtitle directory
	if err := os.MkdirAll(subtitleDir, 0755); err != nil {
		return fmt.Errorf("failed to create subtitle directory: %w", err)
	}

	for _, sub := range trackInfo.SubtitleTracks {
		name := sub.Name
		if name == "" {
			name = sub.Language
		}
		if name == "" {
			name = fmt.Sprintf("track%d", sub.Index)
		}

		outputFile := filepath.Join(subtitleDir, fmt.Sprintf("%s.vtt", name))

		// Use ffmpeg to extract subtitle
		_, err := ExtractSubtitle(videoPath, sub.Index, mix.FileTarget(outputFile))
		if err != nil {
			logger.Logger.Warn("Failed to export subtitle", "index", sub.Index, "language", name, "error", err)
			continue
		}
	}

	return nil
}

func ExtractSubtitle(videoPath string, subIndex int, target *mix.TargetFileOrBuffer) (*mix.FileOrBuffer, error) {
	args := []string{
		"-i", videoPath,
		"-map", fmt.Sprintf("0:s:%d", subIndex),
		"-f", "webvtt",
		"-y",
		target.ToPipe(),
	}
	return ffmpeg(context.Background(), mix.File(videoPath), target, args)
}

// GetMediaTrackInfo gets all track information for a media file using ffprobe
func GetMediaTrackInfo(mediaPath string) (*hls.ManifestPlaylist, error) {
	initPaths(false)
	cmd := exec.Command(ffprobePath,
		"-v", "error",
		"-show_entries", "stream=index,codec_type,codec_name,width,height:stream_tags=language,title",
		"-of", "json",
		mediaPath,
	)

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var result struct {
		Streams []struct {
			Index     int    `json:"index"`
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			Tags      struct {
				Language string `json:"language"`
				Title    string `json:"title"`
			} `json:"tags"`
		} `json:"streams"`
	}

	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}

	info := &hls.ManifestPlaylist{
		VideoTracks:    make([]hls.VideoTrack, 0),
		AudioTracks:    make([]hls.AudioTrack, 0),
		SubtitleTracks: make([]hls.SubtitleTrack, 0),
	}

	videoIdx := 0
	audioIdx := 0
	subtitleIdx := 0

	for _, stream := range result.Streams {
		switch stream.CodecType {
		case "video":
			resolution := ""
			if stream.Width > 0 && stream.Height > 0 {
				resolution = fmt.Sprintf("%dx%d", stream.Width, stream.Height)
			}
			info.VideoTracks = append(info.VideoTracks, hls.VideoTrack{
				Index:      videoIdx,
				Codecs:     stream.CodecName,
				Resolution: resolution,
			})
			videoIdx++
		case "audio":
			info.AudioTracks = append(info.AudioTracks, hls.AudioTrack{
				Index:    audioIdx,
				Language: stream.Tags.Language,
			})
			audioIdx++
		case "subtitle":
			name := stream.Tags.Title
			if name == "" {
				name = hls.LanguageName(stream.Tags.Language)
			}
			info.SubtitleTracks = append(info.SubtitleTracks, hls.SubtitleTrack{
				Index:    subtitleIdx,
				Language: stream.Tags.Language,
				Name:     name,
			})
			subtitleIdx++
		}
	}

	return info, nil
}
