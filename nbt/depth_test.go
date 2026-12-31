package nbt

import (
	"errors"
	"strconv"
	"testing"
)

// Lists beside each other are not nested, whatever their elements are.
func TestManyListsInOneCompound(t *testing.T) {
	for _, list := range []any{[]byte{1}, []int32{1}, []int64{1}, []string{"a"}} {
		in := make(map[string]any, maximumNestingDepth+1)
		for i := range maximumNestingDepth + 1 {
			in[strconv.Itoa(i)] = list
		}
		data, err := MarshalEncoding(in, LittleEndian)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := UnmarshalEncoding(data, &out, LittleEndian); err != nil || len(out) != len(in) {
			t.Errorf("%T: %d of %d lists, %v", list, len(out), len(in), err)
		}
	}
}

// depthOf is how many compounds deep m goes through its "in" keys.
func depthOf(v any) int {
	n := 0
	for {
		m, ok := v.(map[string]any)
		if !ok {
			return n
		}
		n, v = n+1, m["in"]
	}
}

// Values packed one into another count as deep as written out. In a network encoding packing
// stops at the limit and each one packed can be written and read back whole; in the saved
// encoding what goes past the limit is written empty, so packing never fails and what is
// written is always read back, cut at the limit.
func TestRawInRawKeepsItsDepth(t *testing.T) {
	for _, enc := range []Encoding{NetworkLittleEndian, LittleEndian} {
		r, err := MarshalRaw(map[string]any{}, enc)
		if err != nil {
			t.Fatal(err)
		}
		levels := 1
		for ; levels <= 2*maximumNestingDepth; levels++ {
			next, err := MarshalRaw(map[string]any{"in": r}, enc)
			if err != nil {
				break
			}
			r = next
		}
		_, saved := enc.(littleEndian)
		if saved != (levels > maximumNestingDepth) {
			t.Fatalf("%T: packed %d compounds into each other", enc, levels)
		}
		_, err = MarshalEncoding(map[string]any{"in": r}, enc)
		if saved != (err == nil) {
			t.Fatalf("%T: one deeper than the limit: %v", enc, err)
		}
		data, err := MarshalEncoding(r, enc)
		if err != nil {
			t.Fatalf("%T: %v", enc, err)
		}
		var out map[string]any
		if err := UnmarshalEncoding(data, &out, enc); err != nil {
			t.Fatalf("%T: read back: %v", enc, err)
		}
		// Cut, the deepest one read back is the empty compound at the limit.
		want := levels
		if saved {
			want = maximumNestingDepth
		}
		if depthOf(out) != want {
			t.Errorf("%T: read back %d deep, want %d", enc, depthOf(out), want)
		}
	}
}

// deepList is a saved list holding one compound n deep.
func deepList(n int) []byte {
	b := make([]byte, 0, 6*n)
	b = append(b, byte(tagStruct), 1, 0, 0, 0)
	for range n - 1 {
		b = append(b, byte(tagStruct), 2, 0, 'i', 'n')
	}
	for range n {
		b = append(b, byte(tagEnd))
	}
	return b
}

// A saved value too deep (as older encoders wrote) is read past where the limit is, keeping
// all else; a list of it from disk is written again cut at the limit, and read back.
func TestSavedTooDeep(t *testing.T) {
	deep := deepList(2 * maximumNestingDepth)
	doc := append([]byte{byte(tagStruct), 0, 0, byte(tagSlice), 4, 0, 'd', 'e', 'e', 'p'}, deep...)
	doc = append(doc, byte(tagString), 4, 0, 'k', 'e', 'p', 't', 2, 0, 'o', 'k', byte(tagEnd))
	var out map[string]any
	if err := UnmarshalEncoding(doc, &out, LittleEndian); err != nil {
		t.Fatal(err)
	}
	if out["kept"] != "ok" {
		t.Errorf("value after the deep one: %v", out["kept"])
	}
	list, _ := out["deep"].([]any)
	if len(list) != 1 || depthOf(list[0]) >= maximumNestingDepth {
		t.Errorf("deep list read as %d long, %d deep", len(list), depthOf(list[0]))
	}
	data, err := MarshalEncoding(map[string]any{"deep": RawList(deep, LittleEndian)}, LittleEndian)
	if err != nil {
		t.Fatalf("a list from disk past the limit: %v", err)
	}
	var back map[string]any
	if err := UnmarshalEncoding(data, &back, NetworkLittleEndian); err != nil {
		t.Errorf("a list from disk past the limit, read back: %v", err)
	}
	if _, err := MarshalEncoding(map[string]any{"deep": RawList(deepList(8), LittleEndian)}, LittleEndian); err != nil {
		t.Errorf("a shallow list from disk: %v", err)
	}
}

// From the network, a value too deep is refused whole.
func TestNetworkTooDeep(t *testing.T) {
	doc := make([]byte, 0, 10*maximumNestingDepth+3)
	doc = append(doc, byte(tagStruct), 0)
	for range 2 * maximumNestingDepth {
		doc = append(doc, byte(tagStruct), 2, 'i', 'n')
	}
	for range 2*maximumNestingDepth + 1 {
		doc = append(doc, byte(tagEnd))
	}
	var out map[string]any
	if err := UnmarshalEncoding(doc, &out, NetworkLittleEndian); !errors.As(err, &MaximumDepthReachedError{}) {
		t.Errorf("read: %v", err)
	}
}
