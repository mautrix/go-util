// Copyright (c) 2022 Sumner Evans
// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package ffmpeg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rs/zerolog"

	"go.mau.fi/util/exmime"
	"go.mau.fi/util/exzerolog"
)

var ffmpegDefaultParams = []string{"-hide_banner", "-loglevel", "warning"}

var ffmpegPath, ffprobePath string

func init() {
	ffmpegPath, _ = exec.LookPath("ffmpeg")
	ffprobePath, _ = exec.LookPath("ffprobe")
}

// Supported returns whether ffmpeg is available on the system.
//
// ffmpeg is considered to be available if a binary called ffmpeg is found in $PATH,
// or if [SetPath] has been called explicitly with a non-empty path.
func Supported() bool {
	return ffmpegPath != ""
}

func DefaultExecutor(ctx context.Context, args []string) error {
	if ffmpegPath == "" {
		return fmt.Errorf("ffmpeg not found in $PATH")
	}
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	ctxLog := zerolog.Ctx(ctx).With().Str("command", "ffmpeg").Logger()
	logWriter := exzerolog.NewLogWriter(ctxLog).WithLevel(zerolog.WarnLevel)
	cmd.Stdout = logWriter
	cmd.Stderr = logWriter
	ctxLog.Debug().Strs("args", args).Msg("Executing ffmpeg")
	return cmd.Run()
}

var executor = DefaultExecutor

// SetExecutor overrides the function used to create the ffmpeg subprocess.
//
// The function gets the full list of command-line arguments to pass to ffmpeg,
// and is expected to return an error if the command returns a non-zero exit code.
//
// Note that [Supported] will still return false if ffmpeg wasn't found in $PATH and [SetPath] wasn't called.
func SetExecutor(fn func(context.Context, []string) error) {
	executor = fn
}

// SetPath overrides the path to the ffmpeg binary.
func SetPath(path string) {
	ffmpegPath = path
}

func ProbeSupported() bool {
	return ffprobePath != ""
}

// SetProbePath overrides the path to the ffprobe binary.
func SetProbePath(path string) {
	ffprobePath = path
}

// ConvertPath converts a media file on the disk using ffmpeg and auto-generates the output file name.
//
// Args:
// * inputFile: The full path to the file.
// * outputExtension: The extension that the output file should be.
// * inputArgs: Arguments to tell ffmpeg how to parse the input file.
// * outputArgs: Arguments to tell ffmpeg how to convert the file to reach the wanted output.
// * removeInput: Whether the input file should be removed after converting.
//
// Returns: the path to the converted file.
func ConvertPath(ctx context.Context, inputFile string, outputExtension string, inputArgs []string, outputArgs []string, removeInput bool) (string, error) {
	outputFilename := strings.TrimSuffix(strings.TrimSuffix(inputFile, filepath.Ext(inputFile)), "*") + outputExtension
	return outputFilename, ConvertPathWithDestination(ctx, inputFile, outputFilename, inputArgs, outputArgs, removeInput)
}

// ConvertPathWithDestination converts a media file on the disk using ffmpeg and saves the result to the provided file name.
//
// Args:
// * inputFile: The full path to the file.
// * outputFile: The full path to the output file. Must include the appropriate extension so ffmpeg knows what to convert to.
// * inputArgs: Arguments to tell ffmpeg how to parse the input file.
// * outputArgs: Arguments to tell ffmpeg how to convert the file to reach the wanted output.
// * removeInput: Whether the input file should be removed after converting.
func ConvertPathWithDestination(ctx context.Context, inputFile string, outputFile string, inputArgs []string, outputArgs []string, removeInput bool) error {
	if removeInput {
		defer func() {
			_ = os.Remove(inputFile)
		}()
	}

	args := make([]string, 0, len(ffmpegDefaultParams)+len(inputArgs)+2+len(outputArgs)+1)
	args = append(args, ffmpegDefaultParams...)
	args = append(args, inputArgs...)
	args = append(args, "-i", inputFile)
	args = append(args, outputArgs...)
	args = append(args, outputFile)

	err := executor(ctx, args)
	if err != nil {
		_ = os.Remove(outputFile)
		err = fmt.Errorf("ffmpeg error: %w", err)
		if ctx.Err() != nil {
			err = fmt.Errorf("%w and context error %w", err, context.Cause(ctx))
		}
		return err
	}

	return nil
}

var CreateTempDirFunc = func(ctx context.Context, name string) (string, func(), error) {
	tempdir, err := os.MkdirTemp("", name+"_*")
	return tempdir, func() {
		if tempdir != "" {
			_ = os.RemoveAll(tempdir)
		}
	}, err
}

// ConvertBytes converts media data using ffmpeg.
//
// Args:
// * data: The media data to convert
// * outputExtension: The extension that the output file should be.
// * inputArgs: Arguments to tell ffmpeg how to parse the input file.
// * outputArgs: Arguments to tell ffmpeg how to convert the file to reach the wanted output.
// * inputMime: The mimetype of the input data.
//
// Returns: the converted data
func ConvertBytes(ctx context.Context, data []byte, outputExtension string, inputArgs []string, outputArgs []string, inputMime string) ([]byte, error) {
	tempdir, cleanupTemp, err := CreateTempDirFunc(ctx, "mautrix_ffmpeg")
	if err != nil {
		return nil, err
	}
	defer cleanupTemp()
	inputFileName := fmt.Sprintf("%s/input%s", tempdir, exmime.ExtensionFromMimetype(inputMime))
	if !slices.Contains(inputArgs, "-f") {
		demuxer := DemuxerFromMime(inputMime)
		if demuxer == "" {
			return nil, fmt.Errorf("no demuxer found for mimetype %s", inputMime)
		}
		inputArgs = append(inputArgs, "-f", demuxer)
	}

	inputFile, err := os.OpenFile(inputFileName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return nil, fmt.Errorf("failed to open input file: %w", err)
	}
	_, err = inputFile.Write(data)
	if err != nil {
		_ = inputFile.Close()
		return nil, fmt.Errorf("failed to write data to input file: %w", err)
	}
	_ = inputFile.Close()

	outputPath, err := ConvertPath(ctx, inputFileName, outputExtension, inputArgs, outputArgs, false)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(outputPath)
}

func DemuxerFromMime(mime string) string {
	switch exmime.Trim(mime) {
	case "video/mp4", "audio/mp4", "application/mp4", "video/x-m4v", "audio/m4a", "audio/x-m4a":
		return "mp4"
	case "video/quicktime", "video/x-quicktime":
		return "mov"
	case "video/webm", "audio/webm":
		return "webm"
	case "video/matroska", "audio/matroska", "video/x-matroska", "audio/x-matroska", "application/x-matroska":
		return "matroska"
	case "video/avi", "video/x-avi", "video/msvideo", "video/x-msvideo":
		return "avi"
	case "video/mpeg", "video/x-mpeg", "video/x-mpeg2", "video/x-vob", "video/dvd":
		return "mpeg"
	case "video/mp2t", "video/mpegts", "video/x-mpegts":
		return "mpegts"
	case "video/x-flv", "video/flv":
		return "flv"
	case "video/x-ms-wmv", "video/x-ms-asf", "video/x-ms-wm", "audio/x-ms-wma", "application/vnd.ms-asf":
		return "asf"
	case "video/3gpp", "audio/3gpp":
		return "3gp"
	case "video/3gpp2", "audio/3gpp2":
		return "3g2"
	case "video/ogg", "audio/ogg", "application/ogg":
		return "ogg"
	//case "video/dv", "video/x-dv":
	//	return "dv"
	//case "application/mxf", "video/mxf":
	//	return "mxf"
	//case "application/vnd.rn-realmedia", "application/vnd.rn-realmedia-vbr", "audio/vnd.rn-realaudio", "audio/x-pn-realaudio":
	//	return "rm"

	case "video/h264", "video/avc", "video/x-h264":
		return "h264"
	case "video/h265", "video/hevc", "video/x-h265":
		return "hevc"
	case "video/h266", "video/vvc":
		return "vvc"
	//case "video/h263":
	//	return "h263"
	//case "video/h261":
	//	return "h261"
	//case "video/mp4v-es":
	//	return "m4v"
	//case "video/mjpeg", "video/x-motion-jpeg":
	//	return "mjpeg"
	//case "video/x-ivf":
	//	return "ivf"
	//case "video/x-yuv4mpeg":
	//	return "yuv4mpegpipe"

	case "audio/mpeg", "audio/mp3", "audio/x-mp3", "audio/mp2", "audio/x-mpeg", "audio/mpeg3", "audio/x-mpeg-3":
		return "mp3"
	case "audio/aac", "audio/x-aac", "audio/aacp", "audio/aac-adts", "audio/vnd.dlna.adts":
		return "aac"
	case "audio/wav", "audio/wave", "audio/x-wav", "audio/vnd.wave":
		return "wav"
	case "audio/flac", "audio/x-flac":
		return "flac"
	case "audio/opus", "audio/x-opus", "audio/vorbis", "audio/x-vorbis", "audio/x-vorbis+ogg":
		return "ogg"
	case "audio/aiff", "audio/x-aiff", "audio/aif", "audio/x-aif":
		return "aiff"
	case "audio/caf", "audio/x-caf":
		return "caf"
	//case "audio/basic", "audio/au", "audio/x-au", "audio/x-snd":
	//	return "au"
	//case "audio/ac3", "audio/x-ac3":
	//	return "ac3"
	//case "audio/eac3", "audio/x-eac3":
	//	return "eac3"
	//case "audio/ac4":
	//	return "ac4"
	//case "audio/vnd.dts", "audio/dts", "audio/x-dts":
	//	return "dts"
	//case "audio/vnd.dts.hd", "audio/dtshd":
	//	return "dtshd"
	//case "audio/truehd", "audio/x-truehd":
	//	return "truehd"
	case "audio/amr", "audio/amr-wb":
		return "amr"
	//case "audio/ape", "audio/x-ape", "audio/monkeys-audio":
	//	return "ape"
	//case "audio/wavpack", "audio/x-wavpack":
	//	return "wv"
	//case "audio/tta", "audio/x-tta":
	//	return "tta"
	//case "audio/dsf", "audio/x-dsf":
	//	return "dsf"
	//case "audio/x-gsm":
	//	return "gsm"
	//case "audio/x-voc":
	//	return "voc"

	//case "audio/l16":
	//	return "s16be"
	//case "audio/l24":
	//	return "s24be"
	//case "audio/l8":
	//	return "u8"
	//case "audio/pcmu", "audio/x-mulaw":
	//	return "mulaw"
	//case "audio/pcma", "audio/x-alaw":
	//	return "alaw"

	case "image/jpeg", "image/jpg", "image/pjpeg":
		return "jpeg_pipe"
	case "image/png", "image/x-png":
		return "png_pipe"
	case "image/apng", "image/vnd.mozilla.apng":
		return "apng"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp_pipe"
	case "image/bmp", "image/x-bmp", "image/x-ms-bmp":
		return "bmp_pipe"
	case "image/tiff", "image/x-tiff":
		return "tiff_pipe"
	case "image/x-icon", "image/vnd.microsoft.icon":
		return "ico"
	case "image/avif", "image/heif", "image/heic", "image/heif-sequence", "image/heic-sequence":
		return "mov"
	case "image/jxl":
		return "jpegxl_pipe"

	//case "application/vnd.apple.mpegurl", "application/x-mpegurl", "application/mpegurl", "audio/mpegurl", "audio/x-mpegurl":
	//	return "hls"
	//case "application/dash+xml":
	//	return "dash"
	//case "application/sdp":
	//	return "sdp"

	default:
		return ""
	}
}
