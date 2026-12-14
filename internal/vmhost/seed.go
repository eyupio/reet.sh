package vmhost

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

// seedFile is one file on a first-boot disc: Data, or the file at Path,
// which is copied without being held in memory.
type seedFile struct {
	Name string
	Data []byte
	Path string
}

const seedSector = 2048

var seedNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,29}$`)

// Every number on the disc is written in both byte orders, one after the other.
func both32(b []byte, v uint32) {
	binary.LittleEndian.PutUint32(b, v)
	binary.BigEndian.PutUint32(b[4:], v)
}

func both16(b []byte, v uint16) {
	binary.LittleEndian.PutUint16(b, v)
	binary.BigEndian.PutUint16(b[2:], v)
}

func seedRecord(name string, sector, size uint32, directory bool) []byte {
	n := 33 + len(name)
	n += n % 2
	r := make([]byte, n)
	r[0] = byte(n)
	both32(r[2:], sector)
	both32(r[10:], size)
	copy(r[18:], []byte{70, 1, 1, 0, 0, 0, 0}) // 1 January 1970: nothing reads it
	if directory {
		r[25] = 2
	}
	both16(r[28:], 1)
	r[32] = byte(len(name))
	copy(r[33:], name)
	return r
}

// writeSeed writes the disc a guest's first boot reads its instructions
// from: plain ISO 9660 labelled CIDATA, which is where cloud-init looks. It
// is written here so that the host needs no program to make one. A name goes
// on the disc in upper case with ".;1" after it, as the format has it, and
// Linux shows it in lower case with neither.
func writeSeed(path string, files []seedFile) error {
	const rootSector = 20 // after 16 empty sectors, the descriptor, its terminator and two path tables
	type extent struct {
		seedFile
		id           string
		sector, size uint32
	}
	extents := make([]extent, 0, len(files))
	seen := map[string]bool{}
	for _, f := range files {
		if !seedNameRE.MatchString(f.Name) || seen[f.Name] {
			return fmt.Errorf("%q cannot be a file on a first-boot disc, or is there twice", f.Name)
		}
		seen[f.Name] = true
		size := int64(len(f.Data))
		if f.Path != "" {
			info, err := os.Stat(f.Path)
			if err != nil {
				return err
			}
			size = info.Size()
		}
		if size >= 1<<32 {
			return fmt.Errorf("%s is too large for a first-boot disc", f.Name)
		}
		extents = append(extents, extent{seedFile: f, id: strings.ToUpper(f.Name) + ".;1", size: uint32(size)})
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].id < extents[j].id })
	root := append(seedRecord("\x00", rootSector, seedSector, true), seedRecord("\x01", rootSector, seedSector, true)...)
	next := uint32(rootSector + 1)
	for i := range extents {
		extents[i].sector = next
		next += (extents[i].size + seedSector - 1) / seedSector
		root = append(root, seedRecord(extents[i].id, extents[i].sector, extents[i].size, false)...)
	}
	if len(root) > seedSector {
		return fmt.Errorf("%d files are more than a first-boot disc's one directory holds", len(files))
	}

	descriptor := make([]byte, seedSector)
	descriptor[0] = 1
	copy(descriptor[1:], "CD001\x01")
	copy(descriptor[8:], bytes.Repeat([]byte(" "), 64))
	copy(descriptor[40:], "CIDATA")
	both32(descriptor[80:], next) // the whole disc, in sectors
	both16(descriptor[120:], 1)
	both16(descriptor[124:], 1)
	both16(descriptor[128:], seedSector)
	both32(descriptor[132:], 10) // one path table entry: the root
	binary.LittleEndian.PutUint32(descriptor[140:], 18)
	binary.BigEndian.PutUint32(descriptor[148:], 19)
	copy(descriptor[156:], seedRecord("\x00", rootSector, seedSector, true))
	copy(descriptor[190:], bytes.Repeat([]byte(" "), 623))
	for _, date := range []int{813, 830, 847, 864} {
		copy(descriptor[date:], "0000000000000000")
	}
	descriptor[881] = 1
	terminator := make([]byte, seedSector)
	copy(terminator, "\xffCD001\x01")
	paths := make([]byte, 2*seedSector) // the same entry twice, once in each byte order
	paths[0], paths[seedSector] = 1, 1
	binary.LittleEndian.PutUint32(paths[2:], rootSector)
	binary.LittleEndian.PutUint16(paths[6:], 1)
	binary.BigEndian.PutUint32(paths[seedSector+2:], rootSector)
	binary.BigEndian.PutUint16(paths[seedSector+6:], 1)

	disc, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	write := func() error {
		for _, part := range []struct {
			sector uint32
			b      []byte
		}{{16, descriptor}, {17, terminator}, {18, paths}, {rootSector, root}} {
			if _, err := disc.WriteAt(part.b, int64(part.sector)*seedSector); err != nil {
				return err
			}
		}
		for _, e := range extents {
			from := io.Reader(bytes.NewReader(e.Data))
			if e.Path != "" {
				f, err := os.Open(e.Path)
				if err != nil {
					return err
				}
				defer f.Close()
				from = f
			}
			// Exactly the size the directory says, whatever the file has become since.
			n, err := io.Copy(io.NewOffsetWriter(disc, int64(e.sector)*seedSector), io.LimitReader(from, int64(e.size)))
			if err != nil || n != int64(e.size) {
				return fmt.Errorf("%s could not be copied whole to the first-boot disc: %v", e.Name, err)
			}
		}
		return disc.Truncate(int64(next) * seedSector)
	}
	err = write()
	if closed := disc.Close(); err == nil {
		err = closed
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
