/*
 * This file is subject to the terms and conditions defined in
 * file 'LICENSE.md', which is part of this source code package.
 */

package unitype

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readTestFont returns the bytes of the font at `path`.
func readTestFont(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}

// tableRecordPos returns the position in `data` of the table record for
// `table`, failing the test if the font has no such record.
func tableRecordPos(t *testing.T, data []byte, table string) int {
	t.Helper()
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	for i := 0; i < numTables; i++ {
		pos := 12 + 16*i
		if string(data[pos:pos+4]) == table {
			return pos
		}
	}
	t.Fatalf("no %q table record", table)
	return 0
}

// renameTable renames the table record `from` to `to` in `data`, so parsers
// looking for `from` find it absent.
func renameTable(t *testing.T, data []byte, from, to string) {
	t.Helper()
	pos := tableRecordPos(t, data, from)
	copy(data[pos:pos+4], to)
}

// TestSubsetKeepIndices_NoGlyf asserts a font with a loca table but no glyf
// table subsets without dereferencing the missing glyf table.
func TestSubsetKeepIndices_NoGlyf(t *testing.T) {
	data := readTestFont(t, "testdata/FreeSans.ttf")
	renameTable(t, data, "glyf", "xxxx")
	fnt, err := Parse(bytes.NewReader(data))
	require.NoError(t, err)
	require.Nil(t, fnt.glyf)

	sub, err := fnt.SubsetKeepIndices([]GlyphIndex{0, 5})
	require.NoError(t, err)
	assert.Equal(t, 6, int(sub.maxp.numGlyphs))

	sub, err = fnt.SubsetKeepRunes([]rune("abc"))
	require.NoError(t, err)
	assert.NotNil(t, sub)
}

// TestSubset_CmapFormat0 asserts a written subset keeps the format 0 entries
// of the kept characters and drops those of removed glyphs, and that
// subsetting leaves the format 0 entries of the original font alone.
func TestSubset_CmapFormat0(t *testing.T) {
	fnt, err := ParseFile("testdata/wts11.ttf")
	require.NoError(t, err)
	glyphIDs := func(f *Font) []uint8 {
		return f.cmap.subtables["0,1,0"].ctx.(cmapSubtableFormat0).glyphIDArray
	}
	original := append([]uint8(nil), glyphIDs(fnt)...)
	a, z := original['A'], original['z']
	require.True(t, 0 < a && a < z && z < 'z', "glyphs %d, %d", a, z)

	sub, err := fnt.SubsetKeepRunes([]rune("Az"))
	require.NoError(t, err)
	var buf bytes.Buffer
	require.NoError(t, sub.Write(&buf))
	written, err := Parse(bytes.NewReader(buf.Bytes()))
	require.NoError(t, err)

	numGlyphs := int(z) + 1
	require.Equal(t, numGlyphs, int(written.maxp.numGlyphs))
	for code, gid := range original {
		if int(gid) >= numGlyphs {
			gid = 0
		}
		assert.Equal(t, gid, glyphIDs(written)[code], "code %d", code)
	}
	assert.Equal(t, GlyphIndex(a), written.GetCmap(1, 0)['A'])
	assert.Equal(t, GlyphIndex(z), written.GetCmap(1, 0)['z'])
	assert.Equal(t, original, glyphIDs(fnt))
}

// TestSubsetFirst_CmapFormat0 asserts SubsetFirst keeps the format 0 entries of
// the first glyphs only, whatever their character codes.
func TestSubsetFirst_CmapFormat0(t *testing.T) {
	cmap, _ := parseCmapBytes(t, macCmap(map[byte]uint8{1: 5, 'A': 3, 'B': 4, 0xFF: 2}), 10)
	fnt := &Font{font: &font{ot: &offsetTable{}, trec: &tableRecords{}, maxp: &maxpTable{numGlyphs: 10}, cmap: cmap}}

	sub, err := fnt.SubsetFirst(4)
	require.NoError(t, err)
	got := sub.cmap.subtables["0,1,0"].ctx.(cmapSubtableFormat0).glyphIDArray
	want := make([]uint8, 256)
	want['A'], want[0xFF] = 3, 2
	assert.Equal(t, want, got)
}
