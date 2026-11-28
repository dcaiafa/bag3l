package dapserver

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unicode/utf8"
)

// tokenBytes is the size of a generated token: 128 random bits (spec 5).
const tokenBytes = 16

// maxTokenFile bounds how much of a token file is read.
const maxTokenFile = 4096

// generateToken returns a new session token: 128 bits from crypto/rand, hex
// encoded (32 characters).
func generateToken() (string, error) {
	var raw [tokenBytes]byte
	_, err := rand.Read(raw[:])
	if err != nil {
		return "", fmt.Errorf("cannot generate a session token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// readTokenFile reads the session token from path (--debug-token-file).
//
// The file must be a regular file that group and others cannot read or write
// (mode & 0o077 == 0): the token is the only protection of a debuggee that
// listens on the network, and a token that anyone can read protects nothing.
// A symbolic link is followed and the file it points to is the one that is
// checked: the mode that matters is the mode of the file whose content is
// trusted, and a link's own mode is meaningless. The check is made on the open
// file, not on the path, so the file that was checked is the file that is read.
// On Windows, where the permission bits say nothing, the mode is not checked.
//
// The token is the content of the file with one trailing newline ("\n" or
// "\r\n") removed. It must not then be empty, must be valid UTF-8 (the client
// sends it in JSON, which could never carry anything else), and the file must
// not exceed 4 KiB. The error messages name the file and never contain its
// content.
func readTokenFile(path string) (string, error) {
	// O_NONBLOCK keeps the open of a FIFO from waiting for a writer, which would hang
	// the start of the debuggee: it is then found not to be a regular file. It has no
	// effect on a regular file.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("token file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("token file %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("token file %s: not a regular file", path)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("token file %s: mode %04o lets group or others read or write it: run chmod 600 on it",
			path, info.Mode().Perm())
	}

	raw, err := io.ReadAll(io.LimitReader(f, maxTokenFile+1))
	if err != nil {
		return "", fmt.Errorf("token file %s: %w", path, err)
	}
	if len(raw) > maxTokenFile {
		return "", fmt.Errorf("token file %s: larger than %d bytes", path, maxTokenFile)
	}

	// Remove one trailing newline, and only one: the rest of the file is the token.
	if bytes.HasSuffix(raw, []byte("\r\n")) {
		raw = raw[:len(raw)-2]
	} else if bytes.HasSuffix(raw, []byte("\n")) {
		raw = raw[:len(raw)-1]
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("token file %s: the token is empty", path)
	}
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("token file %s: the token is not valid UTF-8", path)
	}
	return string(raw), nil
}

// tokenMatches reports whether presented is the session token. The comparison is
// constant-time in the content (crypto/subtle). Two empty strings compare as
// equal there, so an empty token never matches here, on either side.
func tokenMatches(presented string, token []byte) bool {
	if len(presented) == 0 || len(token) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(presented), token) == 1
}
