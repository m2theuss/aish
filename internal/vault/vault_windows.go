//go:build windows

package vault

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         uint32 = 1
	credPersistLocalMachine uint32 = 2

	// Win32 CRED_MAX_CREDENTIAL_BLOB_SIZE is 2560 bytes.
	// Chunking at 2048 bytes (+ 8-byte header = 2056 bytes) safely supports large RSA-4096 PEM keys.
	winCredChunkHeaderSize = 8
	winCredMaxChunkPayload = 2048
	winCredMaxChunks       = 64
)

var winCredChunkMagic = [4]byte{'A', 'I', 'S', '1'}

var (
	modAdvapi32   = windows.NewLazySystemDLL("advapi32.dll")
	procCredRead  = modAdvapi32.NewProc("CredReadW")
	procCredWrite = modAdvapi32.NewProc("CredWriteW")
	procCredDel   = modAdvapi32.NewProc("CredDeleteW")
	procCredFree  = modAdvapi32.NewProc("CredFree")
)

// winCredentialW matches Win32 CREDENTIALW in wincred.h.
type winCredentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type winCredBackend struct{}

func newPlatformBackend() rawBackend {
	return &winCredBackend{}
}

func (w *winCredBackend) writeRaw(ref string, blob []byte) error {
	if len(blob) == 0 {
		return ErrEmptySecret
	}

	prevChunks := w.readChunkCount(ref)

	chunks := splitChunks(blob, winCredMaxChunkPayload)
	if len(chunks) > winCredMaxChunks || len(chunks) > math.MaxUint16 {
		return fmt.Errorf("%w: secret payload too large (%d bytes)", ErrInvalidSecret, len(blob))
	}
	total := uint16(len(chunks))

	// Write auxiliary chunks 1..N-1 first, then commit chunk 0 as the root entry.
	for i := len(chunks) - 1; i >= 0; i-- {
		frame := make([]byte, winCredChunkHeaderSize+len(chunks[i]))
		copy(frame[0:4], winCredChunkMagic[:])
		binary.BigEndian.PutUint16(frame[4:6], total)
		binary.BigEndian.PutUint16(frame[6:8], uint16(i))
		copy(frame[winCredChunkHeaderSize:], chunks[i])

		err := credWriteEntry(chunkTarget(ref, i), frame)
		clear(frame)
		if err != nil {
			for j := i + 1; j < len(chunks); j++ {
				_ = credDeleteEntry(chunkTarget(ref, j))
			}
			return err
		}
	}

	// Purge trailing chunks left over if overwriting a larger multi-chunk secret.
	for oldIdx := len(chunks); oldIdx < prevChunks; oldIdx++ {
		_ = credDeleteEntry(chunkTarget(ref, oldIdx))
	}
	return nil
}

func (w *winCredBackend) readRaw(ref string) ([]byte, error) {
	firstFrame, err := credReadEntry(chunkTarget(ref, 0))
	if err != nil {
		return nil, err
	}
	defer clear(firstFrame)

	total, idx, firstPayload, err := parseChunkFrame(firstFrame)
	if err != nil {
		return nil, err
	}
	if idx != 0 || total == 0 || total > winCredMaxChunks {
		return nil, fmt.Errorf("%w: invalid root chunk metadata (idx=%d total=%d)", ErrCorruptSecret, idx, total)
	}
	if total == 1 {
		out := make([]byte, len(firstPayload))
		copy(out, firstPayload)
		return out, nil
	}

	assembled := make([]byte, 0, int(total)*winCredMaxChunkPayload)
	assembled = append(assembled, firstPayload...)

	for i := uint16(1); i < total; i++ {
		frame, err := credReadEntry(chunkTarget(ref, int(i)))
		if err != nil {
			clear(assembled)
			if errors.Is(err, ErrSecretNotFound) {
				return nil, fmt.Errorf("%w: missing credential chunk %d/%d", ErrCorruptSecret, i, total)
			}
			return nil, err
		}
		frameTotal, frameIdx, payload, parseErr := parseChunkFrame(frame)
		if parseErr != nil {
			clear(frame)
			clear(assembled)
			return nil, parseErr
		}
		if frameTotal != total || frameIdx != i {
			clear(frame)
			clear(assembled)
			return nil, fmt.Errorf("%w: mismatched chunk header %d/%d", ErrCorruptSecret, frameIdx, frameTotal)
		}
		assembled = append(assembled, payload...)
		clear(frame)
	}
	return assembled, nil
}

func (w *winCredBackend) deleteRaw(ref string) error {
	total := w.readChunkCount(ref)
	if total > 1 {
		for i := 1; i < total; i++ {
			_ = credDeleteEntry(chunkTarget(ref, i))
		}
	}
	return credDeleteEntry(chunkTarget(ref, 0))
}

func (w *winCredBackend) readChunkCount(ref string) int {
	frame, err := credReadEntry(chunkTarget(ref, 0))
	if err != nil {
		return 0
	}
	defer clear(frame)
	total, _, _, err := parseChunkFrame(frame)
	if err != nil || total > winCredMaxChunks {
		return 1
	}
	return int(total)
}

func chunkTarget(ref string, index int) string {
	if index == 0 {
		return ref
	}
	return fmt.Sprintf("%s#%d", ref, index)
}

func splitChunks(data []byte, size int) [][]byte {
	var out [][]byte
	for len(data) > 0 {
		n := size
		if len(data) < n {
			n = len(data)
		}
		out = append(out, data[:n])
		data = data[n:]
	}
	return out
}

func parseChunkFrame(frame []byte) (total uint16, index uint16, payload []byte, err error) {
	if len(frame) <= winCredChunkHeaderSize || !bytes.Equal(frame[:4], winCredChunkMagic[:]) {
		return 0, 0, nil, fmt.Errorf("%w: unrecognized wincred frame header", ErrCorruptSecret)
	}
	total = binary.BigEndian.Uint16(frame[4:6])
	index = binary.BigEndian.Uint16(frame[6:8])
	return total, index, frame[winCredChunkHeaderSize:], nil
}

func credWriteEntry(target string, blob []byte) error {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return fmt.Errorf("utf16 target: %w", err)
	}
	userPtr, err := windows.UTF16PtrFromString("aish")
	if err != nil {
		return fmt.Errorf("utf16 username: %w", err)
	}

	cred := winCredentialW{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     &blob[0],
		Persist:            credPersistLocalMachine,
		UserName:           userPtr,
	}

	r1, _, callErr := procCredWrite.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r1 == 0 {
		return fmt.Errorf("%w: CredWriteW(%q): %v", ErrVaultUnavailable, target, callErr)
	}
	return nil
}

func credReadEntry(target string) ([]byte, error) {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, fmt.Errorf("utf16 target: %w", err)
	}

	var credPtr *winCredentialW
	r1, _, callErr := procCredRead.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	if r1 == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return nil, ErrSecretNotFound
		}
		return nil, fmt.Errorf("%w: CredReadW(%q): %v", ErrVaultUnavailable, target, callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

	if credPtr == nil || credPtr.CredentialBlobSize == 0 || credPtr.CredentialBlob == nil {
		return nil, fmt.Errorf("%w: empty credential blob for %q", ErrCorruptSecret, target)
	}

	src := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	out := make([]byte, len(src))
	copy(out, src)
	return out, nil
}

func credDeleteEntry(target string) error {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return fmt.Errorf("utf16 target: %w", err)
	}

	r1, _, callErr := procCredDel.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
	)
	if r1 == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return ErrSecretNotFound
		}
		return fmt.Errorf("%w: CredDeleteW(%q): %v", ErrVaultUnavailable, target, callErr)
	}
	return nil
}
