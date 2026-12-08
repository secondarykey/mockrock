package transcribe

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jfreymuth/oggvorbis"
)

const whisperSampleRate = 16000

type Config struct {
	Dir     string
	Whisper string
	Model   string
	Lang    string
	Output  string
}

type line struct {
	hash     string
	fileName string
	value    string
}

func TranscribeFile(cfg *Config, oggPath string) (string, error) {
	wavPath, err := oggToWav(oggPath)
	if err != nil {
		return "", fmt.Errorf("convert: %w", err)
	}
	defer os.Remove(wavPath)

	text, err := runWhisper(cfg.Whisper, cfg.Model, wavPath, cfg.Lang)
	if err != nil {
		return "", fmt.Errorf("whisper: %w", err)
	}
	return strings.TrimSpace(text), nil
}

func Run(cfg *Config) error {

	pattern := filepath.Join(cfg.Dir, "*.OGG")
	files, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("glob error: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no OGG files found in %s", cfg.Dir)
	}

	fmt.Printf("Found %d OGG files\n", len(files))

	lines := make([]*line, 0, len(files))
	for i, file := range files {
		name := filepath.Base(file)
		fmt.Printf("[%d/%d] %s ... ", i+1, len(files), name)

		text, err := TranscribeFile(cfg, file)
		if err != nil {
			fmt.Printf("skip (%v)\n", err)
			continue
		}

		hash := fileHash(file)
		lines = append(lines, &line{
			hash:     hash,
			fileName: name,
			value:    text,
		})
		fmt.Println("done")
	}

	fmt.Printf("\nTranscribed %d/%d files\n", len(lines), len(files))
	return saveTSV(cfg.Output, lines)
}

func oggToWav(oggPath string) (string, error) {

	f, err := os.Open(oggPath)
	if err != nil {
		return "", fmt.Errorf("open: %w", err)
	}
	defer f.Close()

	r, err := oggvorbis.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("decode: %w", err)
	}

	srcRate := r.SampleRate()
	channels := r.Channels()

	buf := make([]float32, 8192)
	var samples []float32
	for {
		n, err := r.Read(buf)
		if n > 0 {
			samples = append(samples, buf[:n]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read: %w", err)
		}
	}

	if channels > 1 {
		samples = toMono(samples, channels)
	}

	if srcRate != whisperSampleRate {
		samples = resample(samples, srcRate, whisperSampleRate)
	}

	tmp, err := os.CreateTemp("", "whisper-*.wav")
	if err != nil {
		return "", fmt.Errorf("tmpfile: %w", err)
	}
	defer tmp.Close()

	err = writeWav(tmp, samples, whisperSampleRate)
	if err != nil {
		os.Remove(tmp.Name())
		return "", fmt.Errorf("wav: %w", err)
	}

	return tmp.Name(), nil
}

func toMono(samples []float32, channels int) []float32 {
	mono := make([]float32, len(samples)/channels)
	for i := range mono {
		var sum float32
		for ch := 0; ch < channels; ch++ {
			sum += samples[i*channels+ch]
		}
		mono[i] = sum / float32(channels)
	}
	return mono
}

func resample(samples []float32, srcRate, dstRate int) []float32 {
	ratio := float64(srcRate) / float64(dstRate)
	outLen := int(float64(len(samples)) / ratio)
	out := make([]float32, outLen)
	for i := range out {
		srcIdx := float64(i) * ratio
		idx := int(srcIdx)
		frac := float32(srcIdx - float64(idx))
		if idx+1 < len(samples) {
			out[i] = samples[idx]*(1-frac) + samples[idx+1]*frac
		} else if idx < len(samples) {
			out[i] = samples[idx]
		}
	}
	return out
}

func writeWav(w io.Writer, samples []float32, sampleRate int) error {
	pcm := make([]int16, len(samples))
	for i, s := range samples {
		if s > 1.0 {
			s = 1.0
		} else if s < -1.0 {
			s = -1.0
		}
		pcm[i] = int16(s * 32767)
	}

	dataSize := uint32(len(pcm) * 2)
	fileSize := 36 + dataSize

	// RIFF header
	io.WriteString(w, "RIFF")
	binary.Write(w, binary.LittleEndian, fileSize)
	io.WriteString(w, "WAVE")

	// fmt chunk
	io.WriteString(w, "fmt ")
	binary.Write(w, binary.LittleEndian, uint32(16))
	binary.Write(w, binary.LittleEndian, uint16(1)) // PCM
	binary.Write(w, binary.LittleEndian, uint16(1)) // mono
	binary.Write(w, binary.LittleEndian, uint32(sampleRate))
	binary.Write(w, binary.LittleEndian, uint32(sampleRate*2)) // byte rate
	binary.Write(w, binary.LittleEndian, uint16(2))            // block align
	binary.Write(w, binary.LittleEndian, uint16(16))           // bits per sample

	// data chunk
	io.WriteString(w, "data")
	binary.Write(w, binary.LittleEndian, dataSize)
	return binary.Write(w, binary.LittleEndian, pcm)
}

func runWhisper(whisperPath, modelPath, wavPath, lang string) (string, error) {
	args := []string{
		"-m", modelPath,
		"-f", wavPath,
		"-l", lang,
		"--no-timestamps",
	}
	cmd := command(context.Background(), whisperPath, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func fileHash(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func saveTSV(path string, lines []*line) error {

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create tsv: %w", err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	w.Comma = '\t'
	defer w.Flush()

	w.Write([]string{"No", "FileName", "Text"})
	for i, l := range lines {
		no := fmt.Sprintf("%d", i+1)
		w.Write([]string{no, l.fileName, l.value})
	}

	fmt.Printf("Saved: %s\n", path)
	return nil
}
