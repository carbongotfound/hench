package main

import (
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed win/voice
var voicePack embed.FS

// voiceExe unpacks HenchVoice out of this program the first time. It's named after what's in it, so an update brings its own.
func voiceExe() (string, error) {
	b, err := voicePack.Open("win/voice/HenchVoice.exe.gz")
	if err != nil {
		return "", errors.New("this build of Hench has no dictation in it")
	}
	defer b.Close()
	h := sha256.New()
	io.Copy(h, b)
	dir := filepath.Join(S.dir, "voice")
	exe := filepath.Join(dir, fmt.Sprintf("HenchVoice-%x.exe", h.Sum(nil)[:4]))
	if !missing(exe) {
		return exe, nil
	}
	os.MkdirAll(dir, 0700)
	old, _ := filepath.Glob(filepath.Join(dir, "HenchVoice-*.exe"))
	for _, p := range old {
		os.Remove(p) // one that still runs stays until next time
	}
	b.(io.Seeker).Seek(0, io.SeekStart)
	z, err := gzip.NewReader(b)
	if err != nil {
		return "", err
	}
	f, err := os.Create(exe + ".new")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, z)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(exe+".new", exe)
	}
	return exe, err
}
