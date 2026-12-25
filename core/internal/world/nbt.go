package world

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"strings"
)

const (
	tagEnd = iota
	tagByte
	tagShort
	tagInt
	tagLong
	tagFloat
	tagDouble
	tagByteArray
	tagString
	tagList
	tagCompound
	tagIntArray
	tagLongArray
)

const maxDepth = 512

// anyName pide todo lo que haya en una carpeta. Ahi un byte es un si o no, para
// distinguirlo de un numero que vale 0 o 1
const anyName = "*"

var errFormat = errors.New("NBT invalido")

func readValues(r io.Reader, wanted []string) (map[string]any, error) {
	in := &nbtReader{r: bufio.NewReader(r)}
	if kind := in.byte(); in.err == nil && kind != tagCompound {
		return nil, errFormat
	}
	in.string()
	found := map[string]any{}
	in.collect("", wanted, found)
	if in.err != nil {
		return nil, in.err
	}
	return found, nil
}

type nbtReader struct {
	r   *bufio.Reader
	buf [8]byte
	err error
}

func (n *nbtReader) read(size int) []byte {
	out := n.buf[:size]
	clear(out)
	if n.err == nil {
		_, n.err = io.ReadFull(n.r, out)
	}
	return out
}

func (n *nbtReader) byte() byte { return n.read(1)[0] }

func (n *nbtReader) length() int64 {
	size := int32(binary.BigEndian.Uint32(n.read(4)))
	if size < 0 && n.err == nil {
		n.err = errFormat
	}
	return int64(size)
}

func (n *nbtReader) string() string {
	out := make([]byte, binary.BigEndian.Uint16(n.read(2)))
	if n.err == nil {
		_, n.err = io.ReadFull(n.r, out)
	}
	return string(out)
}

func (n *nbtReader) discard(size int64) {
	if n.err == nil {
		_, n.err = io.CopyN(io.Discard, n.r, size)
	}
}

func (n *nbtReader) collect(prefix string, wanted []string, found map[string]any) {
	every := slices.Contains(wanted, prefix+anyName)
	for n.err == nil {
		kind := n.byte()
		if n.err != nil || kind == tagEnd {
			return
		}
		path := prefix + n.string()
		leads := slices.ContainsFunc(wanted, func(item string) bool { return strings.HasPrefix(item, path+"/") })
		switch exact := every || slices.Contains(wanted, path); {
		case leads && kind == tagCompound:
			n.collect(path+"/", wanted, found)
		case every && kind == tagByte:
			found[path] = n.byte() != 0
		case exact && kind == tagByte:
			found[path] = int64(int8(n.byte()))
		case exact && kind == tagInt:
			found[path] = int64(int32(binary.BigEndian.Uint32(n.read(4))))
		case exact && kind == tagLong:
			found[path] = int64(binary.BigEndian.Uint64(n.read(8)))
		case exact && kind == tagString:
			found[path] = n.string()
		default:
			n.skip(kind, 0)
		}
	}
}

func (n *nbtReader) skip(kind byte, depth int) {
	if n.err != nil {
		return
	}
	if depth > maxDepth {
		n.err = errFormat
		return
	}
	switch kind {
	case tagByte:
		n.discard(1)
	case tagShort:
		n.discard(2)
	case tagInt, tagFloat:
		n.discard(4)
	case tagLong, tagDouble:
		n.discard(8)
	case tagByteArray:
		n.discard(n.length())
	case tagIntArray:
		n.discard(4 * n.length())
	case tagLongArray:
		n.discard(8 * n.length())
	case tagString:
		n.string()
	case tagList:
		item, count := n.byte(), n.length()
		// una lista vacia puede no tener tipo; con elementos seria invalida y
		// recorrerla no gastaria nada del archivo
		if item == tagEnd && count > 0 && n.err == nil {
			n.err = errFormat
		}
		for i := int64(0); i < count && n.err == nil; i++ {
			n.skip(item, depth+1)
		}
	case tagCompound:
		for n.err == nil {
			child := n.byte()
			if n.err != nil || child == tagEnd {
				return
			}
			n.string()
			n.skip(child, depth+1)
		}
	default:
		n.err = errFormat
	}
}
