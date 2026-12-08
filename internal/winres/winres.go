// Package winres generates Windows COFF icon resource objects (.syso) and verifies PE icon
// resources in pure Go without external tools such as rsrc or ImageMagick.
package winres

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"slices"

	"golang.org/x/image/draw"
)

const (
	rtIcon      uint32 = 3
	rtGroupIcon uint32 = 14

	// Gio's Win32 backend loads icon resource ID 1 (see third_party/gioui.org/app/os_windows.go).
	mainIconID uint32 = 1
	langUSEng  uint32 = 0x0409

	imageFileMachineAMD64 uint16 = 0x8664
	imageFileMachineARM64 uint16 = 0xAA64

	imageRelAMD64Addr32NB uint16 = 0x0003
	imageRelARM64Addr32NB uint16 = 0x0002

	rsrcSectionCharacteristics uint32 = 0x40300040 // CNT_INITIALIZED_DATA | MEM_READ | ALIGN_4BYTES
	dirSubdirFlag              uint32 = 0x80000000
)

var defaultIconSizes = []int{16, 24, 32, 48, 64, 128, 256}

type icoSlice struct {
	width      uint8
	height     uint8
	colorCount uint8
	reserved   uint8
	planes     uint16
	bitCount   uint16
	data       []byte
}

// EncodeICOFromPNG encodes a PNG image into a multi-resolution Windows .ico container
// containing PNG-compressed icon frames (supported on Windows Vista/10/11).
func EncodeICOFromPNG(pngData []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, fmt.Errorf("decode PNG icon source: %w", err)
	}
	if src.Bounds().Empty() {
		return nil, errors.New("PNG icon source has empty bounds")
	}

	frames := make([][]byte, 0, len(defaultIconSizes))
	for _, sz := range defaultIconSizes {
		dst := image.NewNRGBA(image.Rect(0, 0, sz, sz))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			return nil, fmt.Errorf("encode %dx%d PNG icon frame: %w", sz, sz, err)
		}
		frames = append(frames, buf.Bytes())
	}

	const headerSize = 6
	const entrySize = 16
	offset := uint32(headerSize + entrySize*len(defaultIconSizes))

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))                       // Reserved
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))                       // Type = ICO
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(defaultIconSizes)))   // Count

	for i, sz := range defaultIconSizes {
		dim := uint8(sz)
		if sz == 256 {
			dim = 0
		}
		out.WriteByte(dim)
		out.WriteByte(dim)
		out.WriteByte(0) // ColorCount
		out.WriteByte(0) // Reserved
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))               // Planes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))              // BitCount
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(frames[i])))  // BytesInRes
		_ = binary.Write(&out, binary.LittleEndian, offset)                  // ImageOffset
		offset += uint32(len(frames[i]))
	}
	for _, f := range frames {
		out.Write(f)
	}
	return out.Bytes(), nil
}

// BuildIconSyso builds a COFF object (.syso) containing RT_ICON and RT_GROUP_ICON resources
// from a Windows .ico file for the requested Go architecture ("amd64" or "arm64").
func BuildIconSyso(icoData []byte, arch string) ([]byte, error) {
	machine, relType, err := coffMachineAndReloc(arch)
	if err != nil {
		return nil, err
	}
	slices, err := parseICO(icoData)
	if err != nil {
		return nil, err
	}
	groupPayload := buildGroupIconPayload(slices)

	rsrcData, relocOffsets := buildRsrcSection(slices, groupPayload)

	const coffHeaderSize = 20
	const sectionHeaderSize = 40
	const relocEntrySize = 10
	const coffSymSize = 18

	rawDataOff := uint32(coffHeaderSize + sectionHeaderSize)
	relocOff := rawDataOff + uint32(len(rsrcData))
	symTableOff := relocOff + uint32(len(relocOffsets)*relocEntrySize)

	var out bytes.Buffer
	out.Grow(int(symTableOff) + coffSymSize + 4)

	// COFF File Header (20 bytes)
	_ = binary.Write(&out, binary.LittleEndian, machine)
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))           // NumberOfSections
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))           // TimeDateStamp
	_ = binary.Write(&out, binary.LittleEndian, symTableOff)         // PointerToSymbolTable
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))           // NumberOfSymbols
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))           // SizeOfOptionalHeader
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))           // Characteristics

	// Section Header ".rsrc" (40 bytes)
	var secName [8]byte
	copy(secName[:], ".rsrc")
	out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // VirtualSize
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // VirtualAddress
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrcData)))
	_ = binary.Write(&out, binary.LittleEndian, rawDataOff)
	_ = binary.Write(&out, binary.LittleEndian, relocOff)
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // PointerToLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(relocOffsets)))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // NumberOfLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, rsrcSectionCharacteristics)

	// Section Data
	out.Write(rsrcData)

	// COFF Relocations pointing each DataEntry.OffsetToData to section symbol 0 (.rsrc)
	for _, rvaFieldOff := range relocOffsets {
		_ = binary.Write(&out, binary.LittleEndian, rvaFieldOff)
		_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // SymbolTableIndex = 0 (.rsrc)
		_ = binary.Write(&out, binary.LittleEndian, relType)
	}

	// Symbol Table: 1 static section symbol for ".rsrc"
	out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // Value
	_ = binary.Write(&out, binary.LittleEndian, int16(1))  // SectionNumber (1-based)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // Type
	out.WriteByte(3)                                       // IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)                                       // NumberOfAuxSymbols

	// Empty COFF String Table (4-byte self length)
	_ = binary.Write(&out, binary.LittleEndian, uint32(4))

	return out.Bytes(), nil
}

func coffMachineAndReloc(arch string) (uint16, uint16, error) {
	switch arch {
	case "amd64", "":
		return imageFileMachineAMD64, imageRelAMD64Addr32NB, nil
	case "arm64":
		return imageFileMachineARM64, imageRelARM64Addr32NB, nil
	default:
		return 0, 0, fmt.Errorf("unsupported Windows arch %q (expected amd64 or arm64)", arch)
	}
}

func parseICO(data []byte) ([]icoSlice, error) {
	if len(data) < 6 {
		return nil, errors.New("ico data too short")
	}
	reserved := binary.LittleEndian.Uint16(data[0:2])
	resType := binary.LittleEndian.Uint16(data[2:4])
	count := binary.LittleEndian.Uint16(data[4:6])
	if reserved != 0 || resType != 1 || count == 0 {
		return nil, fmt.Errorf("invalid ico header (reserved=%d type=%d count=%d)", reserved, resType, count)
	}
	dirEnd := 6 + int(count)*16
	if len(data) < dirEnd {
		return nil, errors.New("ico directory truncated")
	}
	out := make([]icoSlice, 0, count)
	for i := 0; i < int(count); i++ {
		e := data[6+i*16 : 6+(i+1)*16]
		size := binary.LittleEndian.Uint32(e[8:12])
		off := binary.LittleEndian.Uint32(e[12:16])
		if size == 0 || uint64(off)+uint64(size) > uint64(len(data)) {
			return nil, fmt.Errorf("ico slice %d out of bounds (offset=%d size=%d)", i, off, size)
		}
		out = append(out, icoSlice{
			width:      e[0],
			height:     e[1],
			colorCount: e[2],
			reserved:   e[3],
			planes:     binary.LittleEndian.Uint16(e[4:6]),
			bitCount:   binary.LittleEndian.Uint16(e[6:8]),
			data:       data[off : off+size],
		})
	}
	return out, nil
}

func buildGroupIconPayload(slices []icoSlice) []byte {
	var buf bytes.Buffer
	buf.Grow(6 + len(slices)*14)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(slices)))
	for i, s := range slices {
		buf.WriteByte(s.width)
		buf.WriteByte(s.height)
		buf.WriteByte(s.colorCount)
		buf.WriteByte(s.reserved)
		_ = binary.Write(&buf, binary.LittleEndian, s.planes)
		_ = binary.Write(&buf, binary.LittleEndian, s.bitCount)
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(s.data)))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(i+1))
	}
	return buf.Bytes()
}

func buildRsrcSection(icons []icoSlice, groupPayload []byte) ([]byte, []uint32) {
	const dirHdrSize = 16
	const dirEntrySize = 8
	const dataEntrySize = 16

	nIcons := len(icons)
	// Offsets within .rsrc:
	// [0] Root dir: 2 entries (RT_ICON=3, RT_GROUP_ICON=14)
	rootDirOff := uint32(0)
	rtIconDirOff := rootDirOff + dirHdrSize + 2*dirEntrySize
	rtGroupDirOff := rtIconDirOff + dirHdrSize + uint32(nIcons)*dirEntrySize

	// Language dirs (1 entry each): nIcons for RT_ICON, then 1 for RT_GROUP_ICON
	langDirsStart := rtGroupDirOff + dirHdrSize + dirEntrySize
	langDirSize := uint32(dirHdrSize + dirEntrySize)
	dataEntriesStart := langDirsStart + uint32(nIcons+1)*langDirSize
	payloadStart := align4(dataEntriesStart + uint32(nIcons+1)*dataEntrySize)

	payloadOffsets := make([]uint32, nIcons+1)
	curPayload := payloadStart
	for i, ic := range icons {
		payloadOffsets[i] = curPayload
		curPayload = align4(curPayload + uint32(len(ic.data)))
	}
	payloadOffsets[nIcons] = curPayload
	totalSize := align4(curPayload + uint32(len(groupPayload)))

	buf := make([]byte, totalSize)
	relocOffsets := make([]uint32, 0, nIcons+1)

	writeDir := func(off uint32, idEntries uint16) {
		binary.LittleEndian.PutUint16(buf[off+14:off+16], idEntries)
	}
	writeEntry := func(off, id, val uint32) {
		binary.LittleEndian.PutUint32(buf[off:off+4], id)
		binary.LittleEndian.PutUint32(buf[off+4:off+8], val)
	}

	// Level 1: Root (entries sorted ascending by ID: 3 then 14)
	writeDir(rootDirOff, 2)
	writeEntry(rootDirOff+dirHdrSize, rtIcon, dirSubdirFlag|rtIconDirOff)
	writeEntry(rootDirOff+dirHdrSize+dirEntrySize, rtGroupIcon, dirSubdirFlag|rtGroupDirOff)

	// Level 2: RT_ICON (IDs 1..N) and RT_GROUP_ICON (ID 1)
	writeDir(rtIconDirOff, uint16(nIcons))
	for i := 0; i < nIcons; i++ {
		langOff := langDirsStart + uint32(i)*langDirSize
		writeEntry(rtIconDirOff+dirHdrSize+uint32(i)*dirEntrySize, uint32(i+1), dirSubdirFlag|langOff)
	}
	writeDir(rtGroupDirOff, 1)
	groupLangOff := langDirsStart + uint32(nIcons)*langDirSize
	writeEntry(rtGroupDirOff+dirHdrSize, mainIconID, dirSubdirFlag|groupLangOff)

	// Level 3: Language dirs + IMAGE_RESOURCE_DATA_ENTRY + raw payloads
	for i := 0; i <= nIcons; i++ {
		langOff := langDirsStart + uint32(i)*langDirSize
		dataEntryOff := dataEntriesStart + uint32(i)*dataEntrySize
		writeDir(langOff, 1)
		writeEntry(langOff+dirHdrSize, langUSEng, dataEntryOff)

		var payload []byte
		if i < nIcons {
			payload = icons[i].data
		} else {
			payload = groupPayload
		}
		binary.LittleEndian.PutUint32(buf[dataEntryOff:dataEntryOff+4], payloadOffsets[i])
		binary.LittleEndian.PutUint32(buf[dataEntryOff+4:dataEntryOff+8], uint32(len(payload)))
		copy(buf[payloadOffsets[i]:], payload)
		relocOffsets = append(relocOffsets, dataEntryOff)
	}

	return buf, relocOffsets
}

func align4(n uint32) uint32 {
	return (n + 3) &^ 3
}

// VerifyPEHasIcon inspects a compiled Windows PE executable and verifies that it embeds
// an RT_GROUP_ICON resource (ID 1) and all referenced RT_ICON frames.
func VerifyPEHasIcon(exePath string) error {
	f, err := pe.Open(exePath)
	if err != nil {
		return fmt.Errorf("open PE %q: %w", exePath, err)
	}
	defer f.Close()

	sec := f.Section(".rsrc")
	if sec == nil {
		return fmt.Errorf("PE %q has no .rsrc resource section", exePath)
	}
	data, err := sec.Data()
	if err != nil {
		return fmt.Errorf("read .rsrc section of %q: %w", exePath, err)
	}

	rsrcRVA := sec.VirtualAddress
	iconIDs, err := findResourceIDs(data, rtIcon)
	if err != nil || len(iconIDs) == 0 {
		return fmt.Errorf("PE %q missing RT_ICON entries: %v", exePath, err)
	}

	groupDir, err := findResourceSubdir(data, 0, rtGroupIcon)
	if err != nil {
		return fmt.Errorf("PE %q missing RT_GROUP_ICON directory: %w", exePath, err)
	}
	langDir, err := findResourceSubdir(data, groupDir, mainIconID)
	if err != nil {
		return fmt.Errorf("PE %q missing RT_GROUP_ICON ID %d: %w", exePath, mainIconID, err)
	}
	dataEntryOff, err := findFirstDataEntry(data, langDir)
	if err != nil {
		return fmt.Errorf("PE %q missing RT_GROUP_ICON data entry: %w", exePath, err)
	}
	if len(data) < int(dataEntryOff)+16 {
		return fmt.Errorf("PE %q truncated resource data entry", exePath)
	}
	payloadRVA := binary.LittleEndian.Uint32(data[dataEntryOff : dataEntryOff+4])
	payloadSize := binary.LittleEndian.Uint32(data[dataEntryOff+4 : dataEntryOff+8])
	if payloadRVA < rsrcRVA {
		return fmt.Errorf("PE %q invalid RT_GROUP_ICON RVA %#x < .rsrc RVA %#x", exePath, payloadRVA, rsrcRVA)
	}
	relOff := int(payloadRVA - rsrcRVA)
	if relOff+6 > len(data) || relOff+int(payloadSize) > len(data) || payloadSize < 6 {
		return fmt.Errorf("PE %q RT_GROUP_ICON payload out of .rsrc bounds", exePath)
	}

	group := data[relOff : relOff+int(payloadSize)]
	count := int(binary.LittleEndian.Uint16(group[4:6]))
	if binary.LittleEndian.Uint16(group[0:2]) != 0 || binary.LittleEndian.Uint16(group[2:4]) != 1 || count == 0 {
		return fmt.Errorf("PE %q invalid RT_GROUP_ICON directory header", exePath)
	}
	if len(group) < 6+count*14 {
		return fmt.Errorf("PE %q truncated RT_GROUP_ICON entries", exePath)
	}
	for i := 0; i < count; i++ {
		frameID := uint32(binary.LittleEndian.Uint16(group[6+i*14+12 : 6+(i+1)*14]))
		if !slices.Contains(iconIDs, frameID) {
			return fmt.Errorf("PE %q references missing RT_ICON ID %d", exePath, frameID)
		}
	}
	return nil
}

func readDirEntries(data []byte, dirOff uint32) ([]struct{ id, val uint32 }, error) {
	if int(dirOff)+16 > len(data) {
		return nil, errors.New("resource directory truncated")
	}
	named := int(binary.LittleEndian.Uint16(data[dirOff+12 : dirOff+14]))
	idCount := int(binary.LittleEndian.Uint16(data[dirOff+14 : dirOff+16]))
	start := int(dirOff) + 16 + named*8
	end := start + idCount*8
	if end > len(data) {
		return nil, errors.New("resource entries truncated")
	}
	entries := make([]struct{ id, val uint32 }, idCount)
	for i := 0; i < idCount; i++ {
		e := data[start+i*8 : start+(i+1)*8]
		entries[i].id = binary.LittleEndian.Uint32(e[0:4])
		entries[i].val = binary.LittleEndian.Uint32(e[4:8])
	}
	return entries, nil
}

func findResourceSubdir(data []byte, dirOff, targetID uint32) (uint32, error) {
	entries, err := readDirEntries(data, dirOff)
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		if e.id == targetID && e.val&dirSubdirFlag != 0 {
			return e.val &^ dirSubdirFlag, nil
		}
	}
	return 0, fmt.Errorf("resource ID %d not found", targetID)
}

func findResourceIDs(data []byte, typeID uint32) ([]uint32, error) {
	sub, err := findResourceSubdir(data, 0, typeID)
	if err != nil {
		return nil, err
	}
	entries, err := readDirEntries(data, sub)
	if err != nil {
		return nil, err
	}
	ids := make([]uint32, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.id)
	}
	return ids, nil
}

func findFirstDataEntry(data []byte, langDirOff uint32) (uint32, error) {
	entries, err := readDirEntries(data, langDirOff)
	if err != nil || len(entries) == 0 {
		return 0, errors.New("empty language directory")
	}
	if entries[0].val&dirSubdirFlag != 0 {
		return 0, errors.New("unexpected nested directory inside language node")
	}
	return entries[0].val, nil
}
