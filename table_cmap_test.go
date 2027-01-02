/*
 * This file is subject to the terms and conditions defined in
 * file 'LICENSE.md', which is part of this source code package.
 */

package unitype

import (
	"bytes"
	"encoding/binary"
	"os"
	"reflect"
	"runtime"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCmapTableReadWrite(t *testing.T) {
	type expectedCmap struct {
		format         int
		platformID     int
		encodingID     int
		numRuneEntries int
		numMapEntries  int                 // number of entries in the map
		checks         map[rune]GlyphIndex // a few spot checks.
	}
	testcases := []struct {
		fontPath      string
		expectedCmaps map[string]expectedCmap
	}{
		{
			"./testdata/FreeSans.ttf",
			map[string]expectedCmap{
				"4,0,3": {
					4,
					0,
					3,
					3726,
					10378 - 7574 + 1,
					map[rune]GlyphIndex{
						'a':          70,
						' ':          5,
						'!':          6,
						'@':          37,
						'Æ':          138,
						'π':          711,
						rune(0x1FFE): 2193,
					},
				},
				"6,1,0": {
					6,
					1,
					0,
					256,
					10636 - 10381 + 1,
					map[rune]GlyphIndex{
						'a': 70,
						' ': 5,
						'!': 6,
						'@': 37,
						'Æ': 138,
						'π': 711,
					},
				},
				"4,3,1": {
					4,
					3,
					1,
					3726,
					13443 - 10639 + 1,
					map[rune]GlyphIndex{
						'a':          70,
						' ':          5,
						'!':          6,
						'@':          37,
						'Æ':          138,
						'π':          711,
						rune(0x1FFE): 2193,
					},
				},
			},
		},
		{
			"./testdata/wts11.ttf",
			map[string]expectedCmap{
				"4,0,3": {
					4,
					0,
					3,
					14148,
					42387 - 28418 + 1,
					map[rune]GlyphIndex{},
				},
				"0,1,0": {
					0,
					1,
					0,
					256,
					108, // runes that map to a glyph
					map[rune]GlyphIndex{},
				},
				"4,3,1": {
					4,
					3,
					1,
					14148,
					56617 - 42648 + 1,
					map[rune]GlyphIndex{},
				},
			},
		},
		{
			"./testdata/roboto/Roboto-BoldItalic.ttf",
			map[string]expectedCmap{
				"4,0,3": {
					4,
					0,
					3,
					1294,
					896,
					map[rune]GlyphIndex{},
				},
				"4,3,1": {
					4,
					3,
					1,
					1294,
					896,
					map[rune]GlyphIndex{},
				},
				"12,3,10": {
					12,
					3,
					10,
					1294,
					896,
					map[rune]GlyphIndex{},
				},
			},
		},
	}

	for _, tcase := range testcases {
		t.Run(tcase.fontPath, func(t *testing.T) {
			t.Logf("%s", tcase.fontPath)
			f, err := os.Open(tcase.fontPath)
			assert.Equal(t, nil, err)
			defer f.Close()

			br := newByteReader(f)
			fnt, err := parseFont(br)
			assert.Equal(t, nil, err)
			require.NoError(t, err)

			require.NotNil(t, fnt)
			require.NotNil(t, fnt.cmap)
			require.NotNil(t, fnt.cmap.subtables)

			require.Equal(t, len(tcase.expectedCmaps), len(fnt.cmap.subtables))

			for _, key := range fnt.cmap.subtableKeys {
				subtable := fnt.cmap.subtables[key]
				t.Logf("subtable %d %d/%d '%s'", subtable.format, subtable.platformID, subtable.encodingID, key)
				exp := tcase.expectedCmaps[key]
				require.Equal(t, exp.format, subtable.format)
				require.Equal(t, exp.platformID, subtable.platformID)
				require.Equal(t, exp.encodingID, subtable.encodingID)
				require.Equal(t, exp.numRuneEntries, len(subtable.runes))
				require.Equal(t, exp.numMapEntries, len(subtable.cmap))

				t.Logf("- cmap len: %d", len(subtable.cmap))
				// spot checks.
				for r, gid := range exp.checks {
					t.Logf("%c 0x%X", r, r)
					require.Equal(t, gid, subtable.cmap[r])
				}
			}

			// Write, read back and repeat checks.
			var buf bytes.Buffer
			bw := newByteWriter(&buf)
			err = fnt.write(bw)
			require.NoError(t, err)
			err = bw.flush()
			require.NoError(t, err)
			br = newByteReader(bytes.NewReader(buf.Bytes()))
			fnt, err = parseFont(br)
			assert.Equal(t, nil, err)
			require.NoError(t, err)
			require.NotNil(t, fnt)
			require.NotNil(t, fnt.cmap)
			require.NotNil(t, fnt.cmap.subtables)
			require.Equal(t, len(tcase.expectedCmaps), len(fnt.cmap.subtables))
			for _, key := range fnt.cmap.subtableKeys {
				subtable := fnt.cmap.subtables[key]
				t.Logf("2 subtable %d %d/%d '%s'", subtable.format, subtable.platformID, subtable.encodingID, key)
				exp := tcase.expectedCmaps[key]
				require.Equal(t, exp.format, subtable.format)
				require.Equal(t, exp.platformID, subtable.platformID)
				require.Equal(t, exp.encodingID, subtable.encodingID)
				require.Equal(t, exp.numRuneEntries, len(subtable.runes))
				require.Equal(t, exp.numMapEntries, len(subtable.cmap))

				t.Logf("2 - cmap len: %d", len(subtable.cmap))

				// spot checks.
				for r, gid := range exp.checks {
					t.Logf("%c 0x%X", r, r)
					require.Equal(t, gid, subtable.cmap[r])
				}
			}
		})
	}
}

// cmap12Bytes encodes a format 12 subtable body (after the format field) from
// {startCharCode, endCharCode, startGlyphID} groups.
func cmap12Bytes(groups ...[3]uint32) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))                 // reserved
	_ = binary.Write(&buf, binary.BigEndian, uint32(16+12*len(groups))) // length
	_ = binary.Write(&buf, binary.BigEndian, uint32(0))                 // language
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(groups)))       // numGroups
	for _, g := range groups {
		_ = binary.Write(&buf, binary.BigEndian, g)
	}
	return buf.Bytes()
}

// TestParseCmapFormat12_Groups asserts groups map as declared in any order;
// a group overlapping an earlier one is trimmed to the codes it adds, one
// covered by earlier groups is skipped, as are codes beyond U+10FFFF.
func TestParseCmapFormat12_Groups(t *testing.T) {
	f := &font{maxp: &maxpTable{numGlyphs: 10}}
	data := cmap12Bytes(
		[3]uint32{0x61, 0x62, 8},         // a-b -> 8-9, listed out of order
		[3]uint32{0x41, 0x43, 1},         // A-C -> 1-3
		[3]uint32{0x42, 0x44, 5},         // overlaps A-C: trimmed to D -> 7
		[3]uint32{0x41, 0x42, 8},         // covered by A-C: skipped
		[3]uint32{0x110000, 0x110005, 7}, // beyond U+10FFFF: skipped
	)
	st, err := f.parseCmapSubtableFormat12(newByteReader(bytes.NewReader(data)), 3, 10)
	require.NoError(t, err)
	assert.Equal(t, map[rune]GlyphIndex{'A': 1, 'B': 2, 'C': 3, 'D': 7, 'a': 8, 'b': 9}, st.cmap)
}

// TestParseCmapFormat12_ManyGroups asserts a table with many wide groups
// expands at most the Unicode range, however many groups it declares.
func TestParseCmapFormat12_ManyGroups(t *testing.T) {
	var groups [][3]uint32
	for i := uint32(0); i < 400; i++ {
		groups = append(groups, [3]uint32{i * 0x10000, i*0x10000 + 0xFFFF, 0})
	}
	f := &font{maxp: &maxpTable{numGlyphs: 0xFFFF}}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := f.parseCmapSubtableFormat12(newByteReader(bytes.NewReader(cmap12Bytes(groups...))), 3, 10)
	runtime.ReadMemStats(&after)
	require.NoError(t, err)
	assert.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(256<<20), "expansion must stay bounded")
}

// TestParseCmapFormat12_StartGlyphIDRange asserts a startGlyphID beyond
// numGlyphs is rejected rather than truncated to a valid glyph index.
func TestParseCmapFormat12_StartGlyphIDRange(t *testing.T) {
	f := &font{maxp: &maxpTable{numGlyphs: 10}}
	_, err := f.parseCmapSubtableFormat12(newByteReader(bytes.NewReader(cmap12Bytes([3]uint32{0x41, 0x41, 0x10001}))), 3, 10)
	assert.ErrorIs(t, err, errRangeCheck)
}

// TestParseCmapFormat12_TrimPastGlyphs asserts a group trimmed so that its
// first glyph falls past numGlyphs maps nothing, rather than erroring.
func TestParseCmapFormat12_TrimPastGlyphs(t *testing.T) {
	f := &font{maxp: &maxpTable{numGlyphs: 10}}
	data := cmap12Bytes(
		[3]uint32{0x41, 0x50, 1}, // A-P -> 1-9 (stops at numGlyphs)
		[3]uint32{0x41, 0x60, 9}, // trimmed to Q-`, first glyph 9+16 >= numGlyphs
	)
	st, err := f.parseCmapSubtableFormat12(newByteReader(bytes.NewReader(data)), 3, 10)
	require.NoError(t, err)
	_, hasQ := st.cmap['Q']
	assert.False(t, hasQ)
}

// cmap4Bytes encodes a format 4 subtable body (after the format field) from
// parallel segment slices, ending with the required 0xFFFF segment.
func cmap4Bytes(start, end, delta, rangeOffset, glyphIDs []uint16) []byte {
	segCount := len(start) + 1
	var buf bytes.Buffer
	w := func(v interface{}) { _ = binary.Write(&buf, binary.BigEndian, v) }
	w(uint16(2*8 + 2*4*segCount + 2*len(glyphIDs))) // length
	w([]uint16{0, uint16(2 * segCount), 0, 0, 0})   // language, segCountX2, searchRange, entrySelector, rangeShift
	w(append(append([]uint16(nil), end...), 0xFFFF))
	w(uint16(0)) // reservedPad
	w(append(append([]uint16(nil), start...), 0xFFFF))
	w(append(append([]uint16(nil), delta...), 1))
	w(append(append([]uint16(nil), rangeOffset...), 0))
	w(glyphIDs)
	return buf.Bytes()
}

// TestParseCmapFormat4_SegmentOrder asserts segments listed out of start-code
// order map correctly, each indexing glyphIDArray from its own position.
func TestParseCmapFormat4_SegmentOrder(t *testing.T) {
	// Segment 0 maps 'b' and segment 1 maps 'a', both through glyphIDArray:
	// index = idRangeOffset/2 + (c - start) + i - segCount, so with segCount 3
	// and idRangeOffset 6, segment 0 reads glyphIDArray[0] and segment 1 reads
	// glyphIDArray[1].
	data := cmap4Bytes([]uint16{'b', 'a'}, []uint16{'b', 'a'}, []uint16{0, 0}, []uint16{6, 6}, []uint16{5, 7})
	f := &font{maxp: &maxpTable{numGlyphs: 10}}
	st, err := f.parseCmapSubtableFormat4(newByteReader(bytes.NewReader(data)), 3, 1)
	require.NoError(t, err)
	assert.Equal(t, map[rune]GlyphIndex{'a': 7, 'b': 5}, st.cmap)
}

// TestParseCmapFormat4_OverlappingSegments asserts repeated overlapping
// segments are expanded once rather than once per segment.
func TestParseCmapFormat4_OverlappingSegments(t *testing.T) {
	const n = 1000
	start, end, zeros := make([]uint16, n), make([]uint16, n), make([]uint16, n)
	for i := range end {
		end[i] = 0xFFFE
	}
	f := &font{maxp: &maxpTable{numGlyphs: 0xFFFF}}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	st, err := f.parseCmapSubtableFormat4(newByteReader(bytes.NewReader(cmap4Bytes(start, end, zeros, zeros, nil))), 3, 1)
	runtime.ReadMemStats(&after)
	require.NoError(t, err)
	assert.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(64<<20), "overlapping segments must not each be expanded")

	one, err := f.parseCmapSubtableFormat4(newByteReader(bytes.NewReader(cmap4Bytes(start[:1], end[:1], zeros[:1], zeros[:1], nil))), 3, 1)
	require.NoError(t, err)
	assert.True(t, reflect.DeepEqual(one.cmap, st.cmap), "must map the same as a single segment")
}

// TestParseCmapFormat4_PartialOverlap asserts a segment partly overlapping an
// earlier one maps only the codes it adds, still indexing glyphIDArray from
// its own start code.
func TestParseCmapFormat4_PartialOverlap(t *testing.T) {
	// Segment 0 maps a-c to glyphs 1-3 by delta. Segment 1 covers b-d through
	// glyphIDArray: index = idRangeOffset/2 + (c - 'b') + 1 - 3, so 'd' reads
	// glyphIDArray[1] and 'b' (index -1) would be out of bounds if evaluated.
	data := cmap4Bytes([]uint16{'a', 'b'}, []uint16{'c', 'd'}, []uint16{0xFFA0, 0}, []uint16{0, 2}, []uint16{5, 9}) // idDelta 0xFFA0 is 1-'a' mod 65536
	f := &font{maxp: &maxpTable{numGlyphs: 10}}
	st, err := f.parseCmapSubtableFormat4(newByteReader(bytes.NewReader(data)), 3, 1)
	require.NoError(t, err)
	assert.Equal(t, map[rune]GlyphIndex{'a': 1, 'b': 2, 'c': 3, 'd': 9}, st.cmap)
}

// cmapTableBytes encodes a cmap table whose encoding records, given as
// {platformID, encodingID, subtable index}, point at the format 12 subtables.
func cmapTableBytes(records [][3]uint16, subtables ...[]byte) []byte {
	var buf bytes.Buffer
	w := func(v interface{}) { _ = binary.Write(&buf, binary.BigEndian, v) }
	w([]uint16{0, uint16(len(records))})
	offsets := make([]uint32, len(subtables))
	next := uint32(4 + 8*len(records))
	for i, st := range subtables {
		offsets[i] = next
		next += 2 + uint32(len(st))
	}
	for _, rec := range records {
		w([]uint16{rec[0], rec[1]})
		w(offsets[rec[2]])
	}
	for _, st := range subtables {
		w(uint16(12))
		w(st)
	}
	return buf.Bytes()
}

// parseCmapBytes parses data as a font's cmap table.
func parseCmapBytes(t *testing.T, data []byte, numGlyphs uint16) (*cmapTable, uint64) {
	t.Helper()
	f := &font{
		maxp: &maxpTable{numGlyphs: numGlyphs},
		trec: &tableRecords{trMap: map[string]*tableRecord{"cmap": {offset: 0, length: uint32(len(data))}}},
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	cmap, err := f.parseCmap(newByteReader(bytes.NewReader(data)))
	runtime.ReadMemStats(&after)
	require.NoError(t, err)
	return cmap, after.TotalAlloc - before.TotalAlloc
}

// wideCmap12 is a format 12 subtable body mapping the whole Unicode range.
func wideCmap12() []byte {
	var groups [][3]uint32
	for start := uint32(0); start <= maxUnicodeCodePoint; start += 0x10000 {
		groups = append(groups, [3]uint32{start, start + 0xFFFE, 1})
	}
	return cmap12Bytes(groups...)
}

// TestParseCmap_SharedSubtable asserts encoding records pointing at the same
// subtable with the same rune decoding parse it once, and all stay reachable.
func TestParseCmap_SharedSubtable(t *testing.T) {
	var records [][3]uint16
	for enc := uint16(0); enc < 20; enc++ {
		records = append(records, [3]uint16{0, enc, 0}) // platform 0: all decode as UCS-4
	}
	cmap, alloc := parseCmapBytes(t, cmapTableBytes(records, wideCmap12()), 0xFFFF)
	assert.Len(t, cmap.subtableKeys, 20)
	assert.Equal(t, 19, cmap.subtables["12,0,19"].encodingID)
	assert.Less(t, alloc, uint64(256<<20), "a shared subtable must be parsed once")
}

// TestParseCmap_SharedUnicodeWindows asserts a subtable with 16-bit codes that
// the Unicode and Windows platforms share is parsed once.
func TestParseCmap_SharedUnicodeWindows(t *testing.T) {
	data := cmapTableBytes([][3]uint16{{0, 3, 0}, {3, 1, 0}}, cmap4Bytes([]uint16{'a'}, []uint16{'c'}, []uint16{0xFFA0}, []uint16{0}, nil)) // 0xFFA0 is 1-'a' mod 65536
	setSubtableFormat(data, 0, 4)
	cmap, _ := parseCmapBytes(t, data, 10)
	unicode, windows := cmap.subtables["4,0,3"], cmap.subtables["4,3,1"]
	require.NotNil(t, unicode)
	require.NotNil(t, windows)
	assert.Equal(t, 3, windows.platformID)
	assert.Equal(t, map[rune]GlyphIndex{'a': 1, 'b': 2, 'c': 3}, windows.cmap)
	assert.Equal(t, reflect.ValueOf(unicode.cmap).Pointer(), reflect.ValueOf(windows.cmap).Pointer(), "must be parsed once")
}

// TestParseCmap_TotalMappingsCapped asserts parsing stops once distinct
// subtables cost more than maxCmapCost.
func TestParseCmap_TotalMappingsCapped(t *testing.T) {
	var records [][3]uint16
	var subtables [][]byte
	for i := uint16(0); i < 5; i++ {
		records = append(records, [3]uint16{0, i, i})
		subtables = append(subtables, wideCmap12())
	}
	cmap, _ := parseCmapBytes(t, cmapTableBytes(records, subtables...), 0xFFFF)
	assert.Len(t, cmap.subtableKeys, 2, "the first subtable fits the cap; the second passes it; the rest are skipped")
}

// TestParseCmap_ManyTinySubtablesCapped asserts the cap charges each subtable
// for its per-glyph arrays, so many distinct subtables that each map one code
// can't allocate those arrays without bound.
func TestParseCmap_ManyTinySubtablesCapped(t *testing.T) {
	var records [][3]uint16
	var subtables [][]byte
	for i := uint16(0); i < 2000; i++ {
		records = append(records, [3]uint16{0, i, i})
		subtables = append(subtables, cmap12Bytes([3]uint32{'a', 'a', 1}))
	}
	cmap, alloc := parseCmapBytes(t, cmapTableBytes(records, subtables...), 0xFFFF)
	assert.Less(t, len(cmap.subtableKeys), 40)
	assert.Less(t, alloc, uint64(128<<20))
}

// TestWriteCmap_SkippedSubtable asserts a cmap whose parse skipped an
// encoding record (here an unsupported format 14 subtable) is written with a
// table count matching the encoding records written, so it parses back.
func TestWriteCmap_SkippedSubtable(t *testing.T) {
	data := cmapTableBytes([][3]uint16{{3, 10, 0}, {0, 5, 1}}, cmap12Bytes([3]uint32{'a', 'c', 1}), cmap12Bytes([3]uint32{'x', 'x', 1}))
	off := binary.BigEndian.Uint32(data[4+8+4:])
	binary.BigEndian.PutUint16(data[off:], 14)
	cmap, _ := parseCmapBytes(t, data, 10)
	require.Equal(t, []string{"12,3,10"}, cmap.subtableKeys)

	var buf bytes.Buffer
	w := newByteWriter(&buf)
	require.NoError(t, (&font{cmap: cmap}).writeCmap(w))
	require.NoError(t, w.flush())
	written := buf.Bytes()
	assert.Equal(t, uint16(1), binary.BigEndian.Uint16(written[2:4]), "numTables")

	reparsed, _ := parseCmapBytes(t, written, 10)
	assert.Equal(t, cmap.subtableKeys, reparsed.subtableKeys)
	assert.Equal(t, cmap.subtables["12,3,10"].cmap, reparsed.subtables["12,3,10"].cmap)
}

// cmap0Bytes encodes a format 0 subtable body (after the format field) mapping
// the character codes in `glyphs` to glyphs, and all other codes to glyph 0.
func cmap0Bytes(glyphs map[byte]uint8) []byte {
	b := make([]byte, 4+256)
	binary.BigEndian.PutUint16(b, 262)
	for code, gid := range glyphs {
		b[4+int(code)] = gid
	}
	return b
}

// setSubtableFormat sets the format of the subtable that encoding record
// `rec` of the cmap table `data` points at.
func setSubtableFormat(data []byte, rec int, format uint16) {
	off := binary.BigEndian.Uint32(data[4+8*rec+4:])
	binary.BigEndian.PutUint16(data[off:], format)
}

// macCmap returns a cmap table of a Macintosh Roman format 0 subtable mapping
// `glyphs`, followed by a (0,3) format 12 subtable mapping `groups`.
func macCmap(glyphs map[byte]uint8, groups ...[3]uint32) []byte {
	data := cmapTableBytes([][3]uint16{{1, 0, 0}, {0, 3, 1}}, cmap0Bytes(glyphs), cmap12Bytes(groups...))
	setSubtableFormat(data, 0, 0)
	return data
}

// TestParseCmapFormat0 asserts a format 0 subtable maps character codes to
// glyphs. Codes without a glyph of the font are unmapped.
func TestParseCmapFormat0(t *testing.T) {
	// 0x80 is Ä and 0xCA is a no-break space in Macintosh Roman.
	cmap, _ := parseCmapBytes(t, macCmap(map[byte]uint8{'A': 3, 'B': 9, 'C': 10, ' ': 1, 0x80: 4, 0xCA: 1}), 10)
	st := cmap.subtables["0,1,0"]
	require.NotNil(t, st)

	assert.Equal(t, map[rune]GlyphIndex{'A': 3, 'B': 9, ' ': 1, 'Ä': 4, '\u00A0': 1}, st.cmap)
	assert.Equal(t, map[CharCode]GlyphIndex{'A': 3, 'B': 9, ' ': 1, 0x80: 4, 0xCA: 1}, st.charcodeToGID)
	assert.Equal(t, 'Ä', st.runes[4])
	assert.Equal(t, CharCode(0x80), st.charcodes[4])
}

// TestParseCmapFormat0_SameRune asserts the lowest code that has a glyph is
// used for a rune that several codes decode to.
func TestParseCmapFormat0_SameRune(t *testing.T) {
	// (3,5) has no decoder, so the codes from 0x80 all decode to utf8.RuneError.
	data := cmapTableBytes([][3]uint16{{3, 5, 0}}, cmap0Bytes(map[byte]uint8{0x81: 7, 0x82: 5}))
	setSubtableFormat(data, 0, 0)
	cmap, _ := parseCmapBytes(t, data, 10)
	st := cmap.subtables["0,3,5"]
	require.NotNil(t, st)

	assert.Equal(t, map[rune]GlyphIndex{utf8.RuneError: 7}, st.cmap)
	assert.Equal(t, map[CharCode]GlyphIndex{0x81: 7, 0x82: 5}, st.charcodeToGID)
}

// lookupTable is a cmap subtable of the font made by lookupFont. It maps the
// runes from `first` to consecutive glyphs from `glyph`.
type lookupTable struct {
	platformID, encodingID uint16
	first, last            rune
	glyph                  uint32
}

// lookupFont returns a font of 100 glyphs with the format 12 subtables `tables`.
func lookupFont(t *testing.T, tables ...lookupTable) *Font {
	t.Helper()
	var records [][3]uint16
	var subtables [][]byte
	for i, st := range tables {
		records = append(records, [3]uint16{st.platformID, st.encodingID, uint16(i)})
		subtables = append(subtables, cmap12Bytes([3]uint32{uint32(st.first), uint32(st.last), st.glyph}))
	}
	cmap, _ := parseCmapBytes(t, cmapTableBytes(records, subtables...), 100)
	return &Font{font: &font{cmap: cmap}}
}

// TestLookupRunes_Order asserts which subtable is used when several map a rune.
func TestLookupRunes_Order(t *testing.T) {
	order := [][2]uint16{{3, 10}, {0, 6}, {0, 4}, {3, 1}, {0, 3}, {0, 2}, {0, 1}, {0, 0}, {3, 0}, {1, 0}}
	// Subtables are in the font in the reverse order.
	var tables []lookupTable
	for i := len(order) - 1; i >= 0; i-- {
		tables = append(tables, lookupTable{order[i][0], order[i][1], 'A', 'A', uint32(i + 1)})
	}
	for i, id := range order {
		fnt := lookupFont(t, tables[:len(tables)-i]...)
		assert.Equal(t, []GlyphIndex{GlyphIndex(i + 1)}, fnt.LookupRunes([]rune("A")), "(%d,%d) is first", id[0], id[1])
	}
}

// TestLookupRunes_UnicodePlatform asserts runes that Macintosh Roman lacks are
// found in a Unicode platform subtable, and those in both have its glyph.
func TestLookupRunes_UnicodePlatform(t *testing.T) {
	for enc := uint16(0); enc <= 6; enc++ {
		fnt := lookupFont(t, lookupTable{0, enc, 'a', 'ž', 1 /* 'a' */}, lookupTable{1, 0, 'a', 'b', 50})
		if enc == 5 {
			// Variation sequences.
			assert.Equal(t, []GlyphIndex{50, 51, 0}, fnt.LookupRunes([]rune("abc")))
			continue
		}
		assert.Equal(t, []GlyphIndex{1, 2, 3, 'z' - 'a' + 1}, fnt.LookupRunes([]rune("abcz")), "(0,%d)", enc)
	}

	fnt := lookupFont(t, lookupTable{0, 1, 'Ā', 'ő', 1}, lookupTable{1, 0, 'A', 'Z', 90})
	assert.Equal(t, []GlyphIndex{1, 'ć' - 'Ā' + 1, 'ő' - 'Ā' + 1, 90}, fnt.LookupRunes([]rune("ĀćőA")))
}

// TestLookupRunes_Supplementary asserts runes beyond the Basic Multilingual
// Plane are found in a Unicode platform subtable, and only as themselves.
func TestLookupRunes_Supplementary(t *testing.T) {
	for _, enc := range []uint16{4, 6} {
		fnt := lookupFont(t, lookupTable{0, enc, 0x1F600, 0x1F602, 7})
		assert.Equal(t, []GlyphIndex{7, 9, 0}, fnt.LookupRunes([]rune{0x1F600, 0x1F602, 0xF600}), "(0,%d)", enc)
	}
}

// TestLookupRunes_Symbol asserts the characters of a symbol font are found at
// U+F000-U+F0FF, and by their character code.
func TestLookupRunes_Symbol(t *testing.T) {
	// 'Ä' has the character code 0xC4 in the symbol subtable and 0x80 in Macintosh Roman.
	fnt := lookupFont(t, lookupTable{1, 0, 0x80, 0x80, 99}, lookupTable{3, 0, 0xF020, 0xF0FF, 0})
	assert.Equal(t, []GlyphIndex{0x21, 0x21, 0, 0}, fnt.LookupRunes([]rune{0xF041, 'A', 0xF100, 0x100}))

	fnt = lookupFont(t, lookupTable{1, 0, 0x80, 0x80, 99}, lookupTable{3, 0, 0xF0C4, 0xF0C4, 5})
	assert.Equal(t, []GlyphIndex{5, 5}, fnt.LookupRunes([]rune{'Ä', 0xF0C4}))

	// The offset applies to the symbol subtable only.
	fnt = lookupFont(t, lookupTable{3, 1, 0xF041, 0xF041, 5})
	assert.Equal(t, []GlyphIndex{0, 5}, fnt.LookupRunes([]rune{'A', 0xF041}))
}

// TestLookupRunes_Notdef asserts a rune that a subtable maps to glyph 0 is
// looked up in the subtables after it.
func TestLookupRunes_Notdef(t *testing.T) {
	// The format 6 subtable maps the codes 'A' to 'C' to glyphs 9, 0 and 2.
	data := cmapTableBytes([][3]uint16{{3, 1, 0}, {1, 0, 1}},
		[]byte{0, 16, 0, 0, 0, 'A', 0, 3, 0, 9, 0, 0, 0, 2}, cmap0Bytes(map[byte]uint8{'A': 3, 'B': 4}))
	setSubtableFormat(data, 0, 6)
	setSubtableFormat(data, 1, 0)
	cmap, _ := parseCmapBytes(t, data, 10)
	fnt := &Font{font: &font{cmap: cmap}}
	assert.Equal(t, []GlyphIndex{9, 4, 2, 0}, fnt.LookupRunes([]rune("ABCD")))
}

// TestLookupRunes_Format0 asserts runes that the Unicode subtable lacks are
// looked up in a Macintosh Roman format 0 subtable.
func TestLookupRunes_Format0(t *testing.T) {
	data := macCmap(map[byte]uint8{'@': 2, 'A': 3, 0x80: 4}, [3]uint32{'A', 'D', 5})
	cmap, _ := parseCmapBytes(t, data, 10)
	fnt := &Font{font: &font{cmap: cmap}}

	assert.Equal(t, []GlyphIndex{2, 5, 8, 4, 0}, fnt.LookupRunes([]rune("@ADÄE")))
}

// TestGetCmap_SameEncoding asserts the first subtable is returned when the
// font has several for an encoding.
func TestGetCmap_SameEncoding(t *testing.T) {
	data := cmapTableBytes([][3]uint16{{1, 0, 0}, {1, 0, 1}}, cmap0Bytes(map[byte]uint8{'A': 3}), cmap12Bytes([3]uint32{'A', 'A', 5}))
	setSubtableFormat(data, 0, 0)
	cmap, _ := parseCmapBytes(t, data, 10)
	fnt := &Font{font: &font{cmap: cmap}}
	for i := 0; i < 20; i++ {
		assert.Equal(t, map[rune]GlyphIndex{'A': 3}, fnt.GetCmap(1, 0))
	}
}

// cmap6Bytes encodes a format 6 subtable body (after the format field) for
// `language`, mapping the character codes from `first` to `glyphs`.
func cmap6Bytes(language, first uint16, glyphs ...uint16) []byte {
	var buf bytes.Buffer
	n := uint16(len(glyphs))
	_ = binary.Write(&buf, binary.BigEndian, append([]uint16{10 + 2*n, language, first, n}, glyphs...))
	return buf.Bytes()
}

// TestCmap_Languages asserts the first subtable is used when a font has
// several of a format and encoding for different languages, and that the cmap
// table written for it is valid and has the same lookups.
func TestCmap_Languages(t *testing.T) {
	data := cmapTableBytes([][3]uint16{{0, 3, 0}, {1, 0, 1}, {1, 0, 2}, {1, 0, 3}},
		cmap12Bytes([3]uint32{'a', 'c', 1}),
		cmap6Bytes(0, 'A', 4, 5), cmap6Bytes(3, 'A', 6, 7), cmap6Bytes(38, 'A', 8, 9))
	for rec := 1; rec <= 3; rec++ {
		setSubtableFormat(data, rec, 6)
	}
	cmap, _ := parseCmapBytes(t, data, 10)
	mac := map[rune]GlyphIndex{'A': 4, 'B': 5}
	check := func(cmap *cmapTable) {
		fnt := &Font{font: &font{cmap: cmap}}
		assert.Equal(t, mac, fnt.GetCmap(1, 0))
		assert.Equal(t, []GlyphIndex{1, 4, 5}, fnt.LookupRunes([]rune("aAB")))
		assert.Equal(t, []string{"12,0,3", "6,1,0"}, cmap.subtableKeys)
	}
	check(cmap)

	var buf bytes.Buffer
	w := newByteWriter(&buf)
	require.NoError(t, (&font{cmap: cmap}).writeCmap(w))
	require.NoError(t, w.flush())
	written := buf.Bytes()
	require.Equal(t, uint16(2), binary.BigEndian.Uint16(written[2:]), "numTables")
	// The subtables follow the encoding records, one after the other.
	first := uint32(4 + 2*8)
	assert.Equal(t, first, binary.BigEndian.Uint32(written[4+4:]))
	assert.Equal(t, first+16+12, binary.BigEndian.Uint32(written[4+8+4:]))
	assert.Len(t, written, int(first)+16+12+10+2*2)
	reparsed, _ := parseCmapBytes(t, written, 10)
	check(reparsed)
}

// TestParseCmap_RepeatedRecords asserts encoding records that repeat an
// encoding, with the same subtable or others, add no subtables to search.
func TestParseCmap_RepeatedRecords(t *testing.T) {
	records := [][3]uint16{{1, 0, 0}}
	for len(records) < 0xFFFF {
		records = append(records, [3]uint16{3, 1, uint16(1 + len(records)%2)})
	}
	data := cmapTableBytes(records, cmap12Bytes([3]uint32{'a', 'c', 1}), cmap12Bytes([3]uint32{'a', 'c', 4}), cmap12Bytes([3]uint32{'a', 'c', 7}))
	cmap, _ := parseCmapBytes(t, data, 10)
	assert.Equal(t, []string{"12,1,0", "12,3,1"}, cmap.subtableKeys)
	assert.Len(t, cmap.subtables, 2)
	assert.Equal(t, []GlyphIndex{7}, (&Font{font: &font{cmap: cmap}}).LookupRunes([]rune("a")))
}

// TestParseCmapFormat0_MatchesUnicode asserts the format 0 subtable of a real
// font agrees with its Unicode subtable.
func TestParseCmapFormat0_MatchesUnicode(t *testing.T) {
	fnt, err := ParseFile("testdata/wts11.ttf")
	require.NoError(t, err)
	mac, uni := fnt.GetCmap(1, 0), fnt.GetCmap(3, 1)
	for r := '!'; r <= '~'; r++ {
		assert.NotZero(t, mac[r], "%c", r)
		assert.Equal(t, uni[r], mac[r], "%c", r)
	}
}

// TestParseCmapFormat6_GlyphRange asserts codes that a format 6 subtable maps
// beyond the glyphs of the font are unmapped.
func TestParseCmapFormat6_GlyphRange(t *testing.T) {
	// The codes 'A' to 'C' map to glyphs 9, 10 and 2.
	data := cmapTableBytes([][3]uint16{{1, 0, 0}}, []byte{0, 16, 0, 0, 0, 'A', 0, 3, 0, 9, 0, 10, 0, 2})
	setSubtableFormat(data, 0, 6)
	cmap, _ := parseCmapBytes(t, data, 10)
	st := cmap.subtables["6,1,0"]
	require.NotNil(t, st)

	assert.Equal(t, map[rune]GlyphIndex{'A': 9, 'C': 2}, st.cmap)
	assert.Equal(t, map[CharCode]GlyphIndex{'A': 9, 'C': 2}, st.charcodeToGID)
}

// overlappingCmap returns a cmap table of `n` subtables, for the encodings of
// the platform from `encodingID` and each starting `len(header)` bytes after the
// previous one. The last one is followed by `tail`, which they all extend into.
func overlappingCmap(platformID, encodingID uint16, n int, header, tail []byte) []byte {
	var buf bytes.Buffer
	w := func(v interface{}) { _ = binary.Write(&buf, binary.BigEndian, v) }
	w([]uint16{0, uint16(n)})
	for i := 0; i < n; i++ {
		w([]uint16{platformID, encodingID + uint16(i)})
		w(uint32(4 + 8*n + i*len(header)))
	}
	w(bytes.Repeat(header, n))
	w(tail)
	return buf.Bytes()
}

// TestParse_Format6OutOfRangeGlyphsAlloc asserts a font with overlapping
// format 6 subtables that only have glyphs beyond those of the font is parsed
// without allocating for each of their codes.
func TestParse_Format6OutOfRangeGlyphsAlloc(t *testing.T) {
	header := []byte{0, 6, 0, 10, 0, 0, 0, 0, 0xFF, 0xFF} // format, length, language, firstCode, entryCount
	glyphs := bytes.Repeat([]byte{0xFF}, 2*0xFFFF)
	for _, enc := range [][2]uint16{{1, 0}, {3, 11}} {
		cmap := overlappingCmap(enc[0], enc[1], 40, header, glyphs)
		data := readTestFont(t, "testdata/roboto/Roboto-Regular.ttf")
		rec := tableRecordPos(t, data, "cmap")
		binary.BigEndian.PutUint32(data[rec+8:], uint32(len(data)))
		binary.BigEndian.PutUint32(data[rec+12:], uint32(len(cmap)))
		data = append(data, cmap...)

		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		fnt, err := Parse(bytes.NewReader(data))
		runtime.ReadMemStats(&after)
		require.NoError(t, err)
		assert.NotEmpty(t, fnt.cmap.subtableKeys)
		assert.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(64<<20), "encoding %v", enc)
	}
}

// TestParseCmapFormat0_OverlappingAlloc asserts that not all of many
// overlapping format 0 subtables are parsed, and that the allocations for those
// that are stay bounded.
func TestParseCmapFormat0_OverlappingAlloc(t *testing.T) {
	// Format 0 is followed by 14 bytes that are glyph 1 for the subtables before it.
	header := append([]byte{0, 0}, bytes.Repeat([]byte{1}, 14)...)
	data := overlappingCmap(1, 0, 5600, header, bytes.Repeat([]byte{1}, 6+256))
	cmap, alloc := parseCmapBytes(t, data, 100)
	assert.NotEmpty(t, cmap.subtableKeys)
	assert.Less(t, len(cmap.subtableKeys), 4000, "parsing must stop at maxCmapCost")
	assert.Less(t, alloc, uint64(128<<20))
}
