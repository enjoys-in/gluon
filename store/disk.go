package store

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/ProtonMail/gluon/imap"
	"github.com/pierrec/lz4/v4"
	"github.com/sirupsen/logrus"
)

type onDiskStore struct {
	path     string
	gcm      cipher.AEAD
	sem      *Semaphore
	fallback Fallback

	moveLock     sync.RWMutex
	moveStop     chan struct{}
	moveDone     chan struct{}
	moveStopOnce sync.Once
}

func NewCipher(pass []byte) (cipher.AEAD, error) {
	aes, err := aes.NewCipher(hash(pass))
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(aes)
	if err != nil {
		return nil, err
	}

	return gcm, nil
}

func NewOnDiskStore(path string, pass []byte, opt ...Option) (Store, error) {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return nil, err
	}

	gcm, err := NewCipher(pass)
	if err != nil {
		return nil, err
	}

	store := &onDiskStore{
		path: path,
		gcm:  gcm,
	}

	for _, opt := range opt {
		opt.config(store)
	}

	hasFlat, err := hasFlatMessages(path)
	if err != nil {
		return nil, err
	}

	if hasFlat {
		store.moveStop = make(chan struct{})
		store.moveDone = make(chan struct{})

		go func() {
			defer close(store.moveDone)

			store.moveToSubfolders()
		}()
	}

	return store, nil
}

// messagePath returns where a message is stored: in a subfolder named after the first two characters of its ID.
func messagePath(dir string, messageID imap.InternalMessageID) string {
	id := messageID.String()

	return filepath.Join(dir, id[:2], id)
}

func flatMessagePath(dir string, messageID imap.InternalMessageID) string {
	return filepath.Join(dir, messageID.String())
}

func flatMessageID(entry fs.DirEntry) (imap.InternalMessageID, bool) {
	if entry.IsDir() {
		return imap.InternalMessageID{}, false
	}

	messageID, err := imap.InternalMessageIDFromString(entry.Name())
	if err != nil || messageID.String() != entry.Name() {
		return imap.InternalMessageID{}, false
	}

	return messageID, true
}

func hasFlatMessages(dir string) (bool, error) {
	root, err := os.Open(dir)
	if err != nil {
		return false, err
	}
	defer func() {
		_ = root.Close()
	}()

	for {
		entries, err := root.ReadDir(1024)

		for _, entry := range entries {
			if _, ok := flatMessageID(entry); ok {
				return true, nil
			}
		}

		if errors.Is(err, io.EOF) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
}

// moveToSubfolders moves messages stored by the old flat layout into their subfolder, in the background.
// A message left behind (interrupted, stopped or failed move) is still served from the flat layout and moved on the next open.
func (c *onDiskStore) moveToSubfolders() {
	root, err := os.Open(c.path)
	if err != nil {
		return
	}
	defer func() {
		_ = root.Close()
	}()

	for {
		entries, err := root.ReadDir(1024)

		for _, entry := range entries {
			select {
			case <-c.moveStop:
				return

			default:
			}

			if messageID, ok := flatMessageID(entry); ok {
				c.moveToSubfolder(messageID)
			}
		}

		if err != nil {
			return
		}
	}
}

func (c *onDiskStore) moveToSubfolder(messageID imap.InternalMessageID) {
	c.moveLock.Lock()
	defer c.moveLock.Unlock()

	flat, target := flatMessagePath(c.path, messageID), messagePath(c.path, messageID)

	if _, err := os.Lstat(target); err == nil {
		_ = os.Remove(flat)
		return
	}

	if err := os.Rename(flat, target); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err == nil {
			_ = os.Rename(flat, target)
		}
	}
}

func (c *onDiskStore) moving() bool {
	if c.moveDone == nil {
		return false
	}

	select {
	case <-c.moveDone:
		return false

	default:
		return true
	}
}

func (c *onDiskStore) createMessageFile(messageID imap.InternalMessageID) (*os.File, error) {
	c.moveLock.RLock()
	defer c.moveLock.RUnlock()

	path := messagePath(c.path, messageID)

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}

		file, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	}

	return file, err
}

func (c *onDiskStore) openMessageFile(messageID imap.InternalMessageID) (*os.File, error) {
	file, err := os.Open(messagePath(c.path, messageID))
	if errors.Is(err, fs.ErrNotExist) {
		if flat, flatErr := os.Open(flatMessagePath(c.path, messageID)); flatErr == nil {
			return flat, nil
		}
	}

	return file, err
}

func (c *onDiskStore) removeMessageFile(messageID imap.InternalMessageID) error {
	c.moveLock.RLock()
	defer c.moveLock.RUnlock()

	err := os.Remove(messagePath(c.path, messageID))
	if err == nil && !c.moving() {
		return nil
	}

	if flatErr := os.Remove(flatMessagePath(c.path, messageID)); flatErr == nil {
		return nil
	}

	return err
}

const (
	blockSize    = 64 * 4096
	storeVersion = uint32(1)
)

func (c *onDiskStore) Set(messageID imap.InternalMessageID, in io.Reader) error {
	if c.sem != nil {
		c.sem.Lock()
		defer c.sem.Unlock()
	}

	file, err := c.createMessageFile(messageID)
	if err != nil {
		return err
	}
	defer func() {
		err := file.Close()
		if err != nil {
			logrus.WithError(err).Warn("Failed to close file")
		}
	}()

	return c.writeLiteral(file, in)
}

func (c *onDiskStore) writeLiteral(out io.Writer, in io.Reader) error {
	nonce := make([]byte, c.gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}

	if err := writeAll(out, storeHeaderBytes); err != nil {
		return fmt.Errorf("failed to write store header: %w", err)
	}

	reader, writer := io.Pipe()
	defer func(reader *io.PipeReader, writer *io.PipeWriter) {
		_ = reader.Close()
		_ = writer.Close()
	}(reader, writer)

	compressor := lz4.NewWriter(writer)
	if err := compressor.Apply(lz4.BlockSizeOption(lz4.Block64Kb), lz4.ChecksumOption(false)); err != nil {
		return fmt.Errorf("failed to set compressor options: %w", err)
	}

	if sized, ok := in.(interface{ Len() int }); ok {
		if err := compressor.Apply(lz4.SizeOption(uint64(sized.Len()))); err != nil {
			return fmt.Errorf("failed to set compressor options: %w", err)
		}
	}

	go func(in io.Reader) {
		_, err := compressor.ReadFrom(in)
		_ = compressor.Close()
		_ = writer.CloseWithError(err)
	}(in)

	encryptionOverhead := c.gcm.Overhead()
	encryptedBlockSized := getEncryptedBlockSize(c.gcm, blockSize)

	compressedBlock := make([]byte, blockSize)
	encryptedBlock := make([]byte, encryptedBlockSized)

	// Write nonce to file.
	if err := writeAll(out, nonce); err != nil {
		return fmt.Errorf("failed to write nonce to file: %w", err)
	}

	// Write encrypted blocks.
	for {
		// Read at least blockSize from the compressor.
		bytesRead, err := io.ReadFull(reader, compressedBlock)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			if !errors.Is(err, io.ErrUnexpectedEOF) || bytesRead == 0 {
				return err
			}
		}

		// Encrypt the compressed block.
		encryptedBlock = encryptedBlock[:0] // Reset slice.
		encrypted := c.gcm.Seal(encryptedBlock, nonce, compressedBlock[0:bytesRead], nil)
		encryptedLen := bytesRead + encryptionOverhead

		// Write to disk.
		if err := writeAll(out, encrypted[:encryptedLen]); err != nil {
			return fmt.Errorf("failed to write block to disk: %w", err)
		}
	}

	return nil
}

func writeAll(out io.Writer, data []byte) error {
	written, err := out.Write(data)
	if err != nil {
		return err
	}
	if written != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

func (c *onDiskStore) Get(messageID imap.InternalMessageID) ([]byte, error) {
	if c.sem != nil {
		c.sem.Lock()
		defer c.sem.Unlock()
	}

	// Held until the file is closed: a file open on Windows cannot be moved.
	c.moveLock.RLock()
	defer c.moveLock.RUnlock()

	file, err := c.openMessageFile(messageID)
	if err != nil {
		return nil, err
	}
	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	var fileSize int64

	header := make([]byte, len(storeHeaderBytes))
	if _, err := io.ReadFull(file, header); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) && c.fallback != nil {
			result, err := c.readFromFallback(file)
			if err != nil {
				return nil, fmt.Errorf("failed to read from fallback: %w", err)
			}

			return result, nil
		}

		return nil, err
	}

	if !bytes.Equal(header, storeHeaderBytes) {
		if c.fallback != nil {
			result, err := c.readFromFallback(file)
			if err != nil {
				return nil, fmt.Errorf("failed to read from fallback: %w", err)
			}

			return result, nil
		}

		return nil, fmt.Errorf("file is not a valid store file")
	}

	if stat, err := file.Stat(); err == nil {
		fileSize = stat.Size() - int64(len(storeHeaderBytes))
	}

	nonce := make([]byte, c.gcm.NonceSize())

	// Read nonce from file.
	if _, err := io.ReadFull(file, nonce); err != nil {
		return nil, fmt.Errorf("failed to read nonce: %w", err)
	}

	reader, writer := io.Pipe()

	defer func(reader *io.PipeReader) {
		// Writer is closed in the goroutine
		_ = reader.Close()
	}(reader)

	encryptionOverhead := c.gcm.Overhead()
	encryptedBlockSize := getEncryptedBlockSize(c.gcm, blockSize)

	go func() {
		defer func(writer *io.PipeWriter) {
			_ = writer.Close()
		}(writer)

		readBuffer := make([]byte, encryptedBlockSize)
		decryptBuffer := make([]byte, blockSize)
		totalBytesRead := 0

		for {
			// Read up to encryptedBlockSize bytes from disk.
			bytesRead, err := io.ReadFull(file, readBuffer)
			if err != nil {
				if errors.Is(err, io.EOF) {
					if totalBytesRead == 0 {
						_ = writer.CloseWithError(fmt.Errorf("missing encrypted payload: %w", io.ErrUnexpectedEOF))
					}
					return
				}

				if !errors.Is(err, io.ErrUnexpectedEOF) {
					_ = writer.CloseWithError(err)
					return
				}
			}

			// Decrypt read bytes.
			decryptBuffer = decryptBuffer[:0] // Reset slice.

			decrypted, err := c.gcm.Open(decryptBuffer, nonce, readBuffer[0:bytesRead], nil)
			if err != nil {
				_ = writer.CloseWithError(fmt.Errorf("failed to decrypt block (offset:%v): %w", totalBytesRead, err))
				return
			}

			decryptedLen := bytesRead - encryptionOverhead

			// Write to pipe so they can be decompressed.
			if _, err := writer.Write(decrypted[0:decryptedLen]); err != nil {
				_ = writer.CloseWithError(err)
				return
			}

			totalBytesRead += bytesRead
		}
	}()

	decompressor := lz4.NewReader(reader)

	var b bytes.Buffer

	b.Grow(literalSize(decompressor, fileSize))

	if _, err := decompressor.WriteTo(&b); err != nil {
		return nil, fmt.Errorf("failed to decompress block: %w", err)
	}

	return b.Bytes(), nil
}

// literalSize returns the size recorded when the literal was stored, or its size on disk when none was recorded.
func literalSize(decompressor *lz4.Reader, fileSize int64) int {
	if _, err := decompressor.Read(nil); err == nil && decompressor.Size() > 0 {
		return decompressor.Size()
	}

	return int(fileSize)
}

func (c *onDiskStore) Delete(messageIDs ...imap.InternalMessageID) error {
	if c.sem != nil {
		c.sem.Lock()
		defer c.sem.Unlock()
	}

	for _, messageID := range messageIDs {
		if err := c.removeMessageFile(messageID); err != nil {
			return err
		}
	}

	return nil
}

func (c *onDiskStore) List() ([]imap.InternalMessageID, error) {
	if c.sem != nil {
		c.sem.Lock()
		defer c.sem.Unlock()
	}

	c.moveLock.RLock()
	defer c.moveLock.RUnlock()

	var ids []imap.InternalMessageID

	if err := filepath.WalkDir(c.path, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			return nil
		}

		id, err := imap.InternalMessageIDFromString(entry.Name())
		if err != nil {
			logrus.WithError(err).Errorf("Invalid id file in cache: %v", entry.Name())
			return nil
		}

		ids = append(ids, id)

		return nil
	}); err != nil {
		return nil, err
	}

	return ids, nil
}

func (c *onDiskStore) Close() error {
	if c.moveStop != nil {
		c.moveStopOnce.Do(func() { close(c.moveStop) })
		<-c.moveDone
	}

	return nil
}

type OnDiskStoreBuilder struct{}

func (*OnDiskStoreBuilder) New(path, userID string, passphrase []byte) (Store, error) {
	storePath := filepath.Join(path, userID)

	return NewOnDiskStore(storePath, passphrase)
}

func (*OnDiskStoreBuilder) Delete(path, userID string) error {
	storePath := filepath.Join(path, userID)

	return os.RemoveAll(storePath)
}

func (c *onDiskStore) readFromFallback(file *os.File) ([]byte, error) {
	if pos, err := file.Seek(0, 0); err != nil {
		return nil, err
	} else if pos != 0 {
		return nil, fmt.Errorf("failed to rewind file to start")
	}

	return c.fallback.Read(c.gcm, file)
}

func getEncryptedBlockSize(aead cipher.AEAD, blockSize int) int {
	return blockSize + aead.Overhead()
}

func makeGluonHeaderBytes() []byte {
	const StoreHeaderID = "GLUON-CACHE"

	version := make([]byte, 4)

	binary.LittleEndian.PutUint32(version, storeVersion)

	return append([]byte(StoreHeaderID), version...)
}

var storeHeaderBytes = makeGluonHeaderBytes()
