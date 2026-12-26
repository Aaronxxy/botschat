package server

// NPZ is the only archive exception. Do not extract, execute or deserialize
// arrays. Validate the entire bounded stream, including NPY shape/byte count
// and ZIP checksums. A different suffix never opts arbitrary ZIP files in.
import (
	"archive/zip"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const npzMime = "application/x-npz"

func uploadType(name string, head []byte, path string, size int64) string {
	mt := fileType(name, head)
	if !strings.HasSuffix(strings.ToLower(name), ".npz") {
		return mt
	}
	if mt != "application/zip" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if !numpyArchive(f, size) {
		return ""
	}
	return npzMime
}

func numpyArchive(src io.ReaderAt, size int64) bool {
	le := binary.LittleEndian
	var end [22]byte
	if size < int64(len(end)) || size > maxTransfer {
		return false
	}
	if _, err := src.ReadAt(end[:], size-22); err != nil || le.Uint32(end[:]) != 0x06054b50 || le.Uint32(end[4:]) != 0 || le.Uint16(end[20:]) != 0 {
		return false
	}
	count := le.Uint16(end[10:])
	start := int64(le.Uint32(end[16:]))
	if count == 0 || count > 256 || le.Uint16(end[8:]) != count || le.Uint32(end[12:]) > 1<<20 || start+int64(le.Uint32(end[12:])) != size-22 {
		return false
	}
	z, err := zip.NewReader(src, size)
	if err != nil || len(z.File) != int(count) {
		return false
	}
	seen := map[string]bool{}
	var expanded uint64
	var offset int64
	for _, part := range z.File {
		name := strings.ToLower(part.Name)
		if !utf8.ValidString(part.Name) || len(name) > 255 || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".npy") || strings.ContainsAny(name, "/\\:") || strings.IndexFunc(name, unicode.IsControl) >= 0 || seen[name] || part.Comment != "" || !part.Mode().IsRegular() {
			return false
		}
		seen[name] = true
		if part.Flags & ^uint16(0x808) != 0 || part.Method != zip.Store && part.Method != zip.Deflate || part.UncompressedSize64 > maxTransfer-expanded || part.CompressedSize64 > maxTransfer {
			return false
		}
		expanded += part.UncompressedSize64
		// Check local/central agreement, rejecting overlapping, hidden or
		// prepended records. NumPy writes a local ZIP64 extra even for small arrays.
		var h [30]byte
		if _, err := src.ReadAt(h[:], offset); err != nil || le.Uint32(h[:]) != 0x04034b50 || le.Uint16(h[6:]) != part.Flags || le.Uint16(h[8:]) != part.Method || int(le.Uint16(h[26:])) != len(part.Name) {
			return false
		}
		localName := make([]byte, len(part.Name))
		if _, err := src.ReadAt(localName, offset+30); err != nil || string(localName) != part.Name {
			return false
		}
		dataAt, err := part.DataOffset()
		if err != nil || dataAt != offset+30+int64(len(localName))+int64(le.Uint16(h[28:])) {
			return false
		}
		extra := le.Uint16(h[28:])
		if part.Flags&8 == 0 {
			if le.Uint32(h[14:]) != part.CRC32 {
				return false
			}
			switch extra {
			case 0:
				if uint64(le.Uint32(h[18:])) != part.CompressedSize64 || uint64(le.Uint32(h[22:])) != part.UncompressedSize64 {
					return false
				}
			case 20:
				var sizes [20]byte
				if _, err := src.ReadAt(sizes[:], dataAt-20); err != nil || le.Uint32(sizes[:]) != 0x00100001 || le.Uint64(sizes[4:]) != part.UncompressedSize64 || le.Uint64(sizes[12:]) != part.CompressedSize64 || le.Uint32(h[18:]) != 0xffffffff || le.Uint32(h[22:]) != 0xffffffff {
					return false
				}
			default:
				return false
			}
		} else if extra != 0 {
			return false
		}
		offset = dataAt + int64(part.CompressedSize64)
		if part.Flags&8 != 0 {
			var descriptor [16]byte
			if _, err := src.ReadAt(descriptor[:], offset); err != nil || le.Uint32(descriptor[:]) != 0x08074b50 || le.Uint32(descriptor[4:]) != part.CRC32 || uint64(le.Uint32(descriptor[8:])) != part.CompressedSize64 || uint64(le.Uint32(descriptor[12:])) != part.UncompressedSize64 {
				return false
			}
			offset += 16
		}
		if offset > start {
			return false
		}
		in, err := part.Open()
		if err != nil {
			return false
		}
		crc := crc32.NewIEEE()
		valid := numpyArray(io.TeeReader(in, crc), int64(part.UncompressedSize64)) && crc.Sum32() == part.CRC32
		if in.Close() != nil || !valid {
			return false
		}
	}
	return offset == start
}

// Match NumPy's canonical primitive dtype header. Structured and object
// arrays (which can contain pickle data) are deliberately unsupported.
var numpyHeader = regexp.MustCompile(`^\{\s*'descr':\s*'[<>=|]([biufcSUMm])([0-9]{1,8})(\[[A-Za-z0-9]+\])?',\s*'fortran_order':\s*(?:True|False),\s*'shape':\s*\(([0-9, ]*)\),\s*\}\s*\n$`)

func numpyArray(input io.Reader, size int64) bool {
	var magic [8]byte
	if _, err := io.ReadFull(input, magic[:]); err != nil || string(magic[:6]) != "\x93NUMPY" || magic[7] != 0 {
		return false
	}
	var n [4]byte
	width := 4
	switch magic[6] {
	case 1:
		width = 2
	case 2, 3:
	default:
		return false
	}
	if _, err := io.ReadFull(input, n[:width]); err != nil {
		return false
	}
	length := binary.LittleEndian.Uint32(n[:])
	if length == 0 || length > 10000 {
		return false
	}
	h := make([]byte, int(length))
	if _, err := io.ReadFull(input, h); err != nil {
		return false
	}
	m := numpyHeader.FindStringSubmatch(string(h))
	if m == nil {
		return false
	}
	unit, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil || unit <= 0 || unit > maxTransfer {
		return false
	}
	if m[3] != "" && m[1] != "m" && m[1] != "M" {
		return false
	}
	switch m[1] {
	case "b":
		if unit != 1 {
			return false
		}
	case "i", "u":
		if unit != 1 && unit != 2 && unit != 4 && unit != 8 {
			return false
		}
	case "f":
		if unit != 2 && unit != 4 && unit != 8 && unit != 16 {
			return false
		}
	case "c":
		if unit != 8 && unit != 16 && unit != 32 {
			return false
		}
	case "m", "M":
		if unit != 8 {
			return false
		}
	case "U":
		unit *= 4
	}
	shape := strings.TrimSuffix(strings.TrimSpace(m[4]), ",")
	if shape != "" {
		dims := strings.Split(shape, ",")
		if len(dims) > 64 {
			return false
		}
		for _, d := range dims {
			n, err := strconv.ParseInt(strings.TrimSpace(d), 10, 64)
			if err != nil || n > maxTransfer || n > 0 && unit > maxTransfer/n {
				return false
			}
			unit *= n
		}
	}
	if unit+int64(8+width+len(h)) != size {
		return false
	}
	read, err := io.Copy(io.Discard, io.LimitReader(input, unit+1))
	return err == nil && read == unit
}
