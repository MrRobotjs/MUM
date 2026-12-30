package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/crypto/argon2"
)

// A backup is one file: a line that says what kind of file it is, a line of
// JSON that says which backup it is, and then the files of the data folder as
// a compressed archive. With a backup password the archive is encrypted in
// chunks with AES-256-GCM. Every chunk is bound to the two lines above it, to
// its place and to whether it is the last one, so a file that was changed,
// reordered or cut short isn't accepted.

const (
	backupExtension   = ".mumbackup"
	backupMagic       = "MUM backup 1\n"
	backupHeaderLimit = 4096
	backupChunk       = 64 << 10
)

// Why a backup was made.
const (
	backupScheduled     = "scheduled"
	backupByHand        = "manual"
	backupBeforeUpdate  = "before_update"
	backupBeforeRestore = "before_restore"
)

var (
	errBackupInvalid  = errors.New("the file is not a complete MUM backup")
	errBackupPassword = errors.New("the backup password is wrong")
)

// backupHeader is what a backup says about itself without its password.
type backupHeader struct {
	MadeAt    string `json:"made_at"`
	Reason    string `json:"reason"`
	Version   string `json:"mum_version"` // of the MUM that used the data
	Migration string `json:"migration"`   // the newest one in the database
	Pictures  bool   `json:"pictures"`
	Instance  string `json:"instance"`
	// Lock is there when a password protects the backup.
	Lock *backupLock `json:"lock,omitempty"`
}

// backupLock says how the key is made from the password. FileSalt gives every
// file a key of its own.
type backupLock struct {
	Salt     []byte `json:"salt"`
	Memory   uint32 `json:"memory"` // KiB
	Time     uint32 `json:"time"`
	Threads  uint8  `json:"threads"`
	FileSalt []byte `json:"file_salt"`
}

// backupArgon2 is the cost of making a key from a backup password. A file can
// be attacked without MUM limiting the tries, so it is higher than for signing
// in. It is a variable only so the test binary can lower it.
var backupArgon2 = argon2Cost{memory: 64 * 1024, time: 3, threads: 1}

func backupPasswordKey(password string, salt []byte, cost argon2Cost) []byte {
	return argon2.IDKey([]byte(password), salt, cost.time, cost.memory, cost.threads, 32)
}

func (h backupHeader) valid() bool {
	if _, err := time.Parse(time.RFC3339Nano, h.MadeAt); err != nil {
		return false
	}
	switch h.Reason {
	case backupScheduled, backupByHand, backupBeforeUpdate, backupBeforeRestore:
	default:
		return false
	}
	// A crafted file must not make MUM use up the computer's memory.
	l := h.Lock
	return l == nil || len(l.Salt) >= 16 && len(l.Salt) <= 64 && len(l.FileSalt) >= 16 && len(l.FileSalt) <= 64 && l.Memory >= 8 && l.Memory <= 256*1024 && l.Time >= 1 && l.Time <= 10 && l.Threads >= 1 && l.Threads <= 8
}

// readBackupHeader reads the two lines. It also returns them as they are,
// which the encryption is bound to.
func readBackupHeader(r *bufio.Reader) (backupHeader, []byte, error) {
	var h backupHeader
	magic := make([]byte, len(backupMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != backupMagic {
		return h, nil, errBackupInvalid
	}
	line := []byte{}
	for {
		b, err := r.ReadByte()
		if err != nil || len(line) >= backupHeaderLimit {
			return h, nil, errBackupInvalid
		}
		if line = append(line, b); b == '\n' {
			break
		}
	}
	if json.Unmarshal(line, &h) != nil || !h.valid() {
		return h, nil, errBackupInvalid
	}
	return h, append(magic, line...), nil
}

func backupCipher(passwordKey []byte, lock *backupLock) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, passwordKey, lock.FileSalt, "MUM backup file v1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// chunkNonce numbers the chunks and marks the last one. The key belongs to one
// file, so no nonce is used twice with it.
func chunkNonce(number uint64, last bool) []byte {
	nonce := make([]byte, 12)
	binary.BigEndian.PutUint64(nonce[3:], number)
	if last {
		nonce[11] = 1
	}
	return nonce
}

type sealedWriter struct {
	w      io.Writer
	aead   cipher.AEAD
	bound  []byte
	plain  []byte
	number uint64
}

func (s *sealedWriter) flush(last bool) error {
	_, err := s.w.Write(s.aead.Seal(nil, chunkNonce(s.number, last), s.plain, s.bound))
	s.number++
	s.plain = s.plain[:0]
	return err
}

func (s *sealedWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		// A full chunk waits until more follows: the last one is marked.
		if len(s.plain) == backupChunk {
			if err := s.flush(false); err != nil {
				return written, err
			}
		}
		n := min(backupChunk-len(s.plain), len(p))
		s.plain = append(s.plain, p[:n]...)
		p, written = p[n:], written+n
	}
	return written, nil
}

func (s *sealedWriter) Close() error { return s.flush(true) }

type sealedReader struct {
	r      *bufio.Reader
	aead   cipher.AEAD
	bound  []byte
	sealed []byte
	plain  []byte
	number uint64
	done   bool
}

func newSealedReader(r io.Reader, aead cipher.AEAD, bound []byte) *sealedReader {
	return &sealedReader{r: bufio.NewReader(r), aead: aead, bound: bound, sealed: make([]byte, backupChunk+aead.Overhead())}
}

// next opens the next chunk. A first chunk that doesn't open means the
// password is wrong; a later one, that the file is damaged.
func (s *sealedReader) next() error {
	n, err := io.ReadFull(s.r, s.sealed)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.Join(errBackupInvalid, err)
	}
	last := err != nil
	if !last {
		if _, err := s.r.Peek(1); errors.Is(err, io.EOF) {
			last = true
		} else if err != nil {
			return err
		}
	}
	s.plain, err = s.aead.Open(nil, chunkNonce(s.number, last), s.sealed[:n], s.bound)
	if err != nil {
		if s.number == 0 {
			return errBackupPassword
		}
		return errBackupInvalid
	}
	s.number++
	s.done = last
	return nil
}

func (s *sealedReader) Read(p []byte) (int, error) {
	for len(s.plain) == 0 {
		if s.done {
			return 0, io.EOF
		}
		if err := s.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, s.plain)
	s.plain = s.plain[n:]
	return n, nil
}

// backupWriter writes the archive of a backup.
type backupWriter struct {
	archive *tar.Writer
	pack    *gzip.Writer
	seal    *sealedWriter
}

// newBackupWriter writes the header and prepares the archive. passwordKey is
// used when the header has a lock.
func newBackupWriter(w io.Writer, h backupHeader, passwordKey []byte) (*backupWriter, error) {
	if h.Lock != nil {
		h.Lock.FileSalt = make([]byte, 32)
		if _, err := rand.Read(h.Lock.FileSalt); err != nil {
			return nil, err
		}
	}
	line, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	head := append([]byte(backupMagic), append(line, '\n')...)
	if len(line) >= backupHeaderLimit || !h.valid() {
		return nil, fmt.Errorf("unusable backup header")
	}
	if _, err := w.Write(head); err != nil {
		return nil, err
	}
	b := &backupWriter{}
	if h.Lock != nil {
		aead, err := backupCipher(passwordKey, h.Lock)
		if err != nil {
			return nil, err
		}
		b.seal = &sealedWriter{w: w, aead: aead, bound: head, plain: make([]byte, 0, backupChunk)}
		w = b.seal
	}
	b.pack = gzip.NewWriter(w)
	b.archive = tar.NewWriter(b.pack)
	return b, nil
}

// add puts one file into the archive.
func (b *backupWriter) add(name string, size int64, content io.Reader) error {
	if err := b.archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Size: size, Mode: 0o600}); err != nil {
		return err
	}
	_, err := io.CopyN(b.archive, content, size)
	return err
}

func (b *backupWriter) Close() error {
	err := errors.Join(b.archive.Close(), b.pack.Close())
	if b.seal != nil && err == nil {
		err = b.seal.Close()
	}
	return err
}

// backupReader reads the files of a backup in the order they were added.
type backupReader struct {
	Header  backupHeader
	archive *tar.Reader
	content io.Reader
	file    *os.File
}

// openBackup opens a backup. unlock makes the key from the lock of a protected
// one; errBackupPassword means that it isn't the right key.
func openBackup(path string, unlock func(*backupLock) []byte) (*backupReader, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	b, err := readBackup(file, unlock)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	b.file = file
	return b, nil
}

func readBackup(r io.Reader, unlock func(*backupLock) []byte) (*backupReader, error) {
	buffered := bufio.NewReaderSize(r, 128<<10)
	h, head, err := readBackupHeader(buffered)
	if err != nil {
		return nil, err
	}
	var content io.Reader = buffered
	if h.Lock != nil {
		aead, err := backupCipher(unlock(h.Lock), h.Lock)
		if err != nil {
			return nil, err
		}
		sealed := newSealedReader(buffered, aead, head)
		if err := sealed.next(); err != nil {
			return nil, err
		}
		content = sealed
	}
	unpacked, err := gzip.NewReader(content)
	if err != nil {
		return nil, errBackupInvalid
	}
	whole := &wholeReader{r: unpacked}
	return &backupReader{Header: h, archive: tar.NewReader(whole), content: whole}, nil
}

// wholeReader turns a damaged or cut-off archive into errBackupInvalid.
type wholeReader struct{ r io.Reader }

func (w *wholeReader) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = errors.Join(errBackupInvalid, err)
	}
	return n, err
}

// next returns the next file's name and size, or io.EOF after the last one,
// when the whole backup was read and found undamaged.
func (b *backupReader) next() (string, int64, error) {
	h, err := b.archive.Next()
	if errors.Is(err, io.EOF) {
		// The archive's checksum and the last chunk come after its last file.
		if _, err := io.Copy(io.Discard, b.content); err != nil {
			return "", 0, err
		}
		return "", 0, io.EOF
	}
	if err != nil || h.Typeflag != tar.TypeReg {
		return "", 0, errors.Join(errBackupInvalid, err)
	}
	return h.Name, h.Size, nil
}

func (b *backupReader) Read(p []byte) (int, error) { return b.archive.Read(p) }

func (b *backupReader) Close() error {
	if b.file == nil {
		return nil
	}
	return b.file.Close()
}
