package secure

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	SegmentSize = 64 << 10

	MaxSegmentSize = 1 << 20

	TagSize = 16

	HeaderSize = 4 + 1 + 4 + noncePrefixSize

	KeySize = 32

	noncePrefixSize = 7
	version         = 2
)

var magic = [4]byte{'H', 'S', 'E', 'C'}

var ErrCorrupt = errors.New("secure：密文驗證失敗")

func NewDEK() ([]byte, error) {
	dek := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, fmt.Errorf("secure：產生 DEK：%w", err)
	}
	return dek, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("secure：金鑰必須是 %d 位元組", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func segmentNonce(prefix []byte, seq uint32, last bool) []byte {
	n := make([]byte, 12)
	copy(n, prefix)
	binary.BigEndian.PutUint32(n[noncePrefixSize:], seq)
	if last {
		n[11] = 1
	}
	return n
}

type Chunk struct {
	Asset ids.AssetID
	Index uint32
	Count uint32
}

func (c Chunk) valid() bool { return c.Count > 0 && c.Index < c.Count }

func (c Chunk) aad(header []byte) []byte {
	out := make([]byte, 0, len(header)+16+8)
	out = append(out, header...)
	asset := c.Asset.UUID()
	out = append(out, asset[:]...)
	out = binary.BigEndian.AppendUint32(out, c.Index)
	out = binary.BigEndian.AppendUint32(out, c.Count)
	return out
}

func EncryptChunk(dst io.Writer, src io.Reader, dek []byte, c Chunk) (int64, error) {
	aead, err := newGCM(dek)
	if err != nil {
		return 0, err
	}
	if !c.valid() {
		return 0, errors.New("secure：上傳段序號或總數不合法")
	}
	header := make([]byte, HeaderSize)
	copy(header, magic[:])
	header[4] = version
	binary.BigEndian.PutUint32(header[5:9], SegmentSize)
	if _, err := io.ReadFull(rand.Reader, header[9:]); err != nil {
		return 0, fmt.Errorf("secure：產生 nonce 前綴：%w", err)
	}
	if _, err := dst.Write(header); err != nil {
		return 0, err
	}
	aad := c.aad(header)
	br := bufio.NewReaderSize(src, SegmentSize+1)
	buf := make([]byte, SegmentSize)
	out := make([]byte, 0, SegmentSize+TagSize)
	var total int64
	for seq := uint64(0); ; seq++ {
		if seq > uint64(^uint32(0)) {
			return total, errors.New("secure：段序號溢位")
		}
		n, err := io.ReadFull(br, buf)
		last := false
		switch {
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			last = true
		case err != nil:
			return total, err
		default:
			if _, perr := br.Peek(1); errors.Is(perr, io.EOF) {
				last = true
			} else if perr != nil {
				return total, perr
			}
		}
		out = aead.Seal(out[:0], segmentNonce(header[9:], uint32(seq), last), buf[:n], aad)
		if _, err := dst.Write(out); err != nil {
			return total, err
		}
		total += int64(n)
		if last {
			return total, nil
		}
	}
}

type Reader struct {
	aead    cipher.AEAD
	br      *bufio.Reader
	header  []byte
	aad     []byte
	segSize int
	seq     uint64
	ct      []byte
	plain   []byte
	pending []byte
	done    bool
	err     error
}

func NewChunkReader(src io.Reader, dek []byte, c Chunk) (*Reader, error) {
	aead, err := newGCM(dek)
	if err != nil {
		return nil, err
	}
	if !c.valid() {
		return nil, ErrCorrupt
	}
	header := make([]byte, HeaderSize)
	if _, err := io.ReadFull(src, header); err != nil {
		return nil, ErrCorrupt
	}
	if [4]byte(header[:4]) != magic || header[4] != version {
		return nil, ErrCorrupt
	}
	seg := binary.BigEndian.Uint32(header[5:9])
	if seg == 0 || seg > MaxSegmentSize {
		return nil, ErrCorrupt
	}
	return &Reader{
		aead: aead, br: bufio.NewReaderSize(src, int(seg)+TagSize+1), header: header, aad: c.aad(header), segSize: int(seg),
		ct: make([]byte, int(seg)+TagSize), plain: make([]byte, 0, int(seg)),
	}, nil
}

func (r *Reader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		if r.done {
			return 0, io.EOF
		}
		r.err = r.nextSegment()
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func (r *Reader) nextSegment() error {
	if r.seq > uint64(^uint32(0)) {
		return errors.New("secure：段序號溢位")
	}
	n, err := io.ReadFull(r.br, r.ct)
	last := false
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		last = true
	case err != nil:
		return err
	default:
		if _, perr := r.br.Peek(1); errors.Is(perr, io.EOF) {
			last = true
		} else if perr != nil {
			return perr
		}
	}
	if n < TagSize {
		return ErrCorrupt
	}
	pt, err := r.aead.Open(r.plain[:0], segmentNonce(r.header[9:], uint32(r.seq), last), r.ct[:n], r.aad)
	if err != nil {
		return ErrCorrupt
	}
	r.seq++
	r.pending = pt
	r.done = last
	return nil
}
