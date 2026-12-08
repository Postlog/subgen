package render

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"slices"
	"strconv"
)

// digestWriter streams canonical type-tagged, length-prefixed values into a SHA-256
// hasher without reflection or intermediate YAML buffers.
type digestWriter struct {
	h   hash.Hash
	num [24]byte
}

func (p *Prepared) hashSections(sec subscriberSections, title, filename string, updateInterval int) [32]byte {
	w := digestWriter{h: sha256.New()}
	w.writeByte('v')
	w.writeByte('2')
	_, _ = w.h.Write(p.staticDigest[:])

	w.writeMap(sec.proxyProviders)
	w.writeMapSlice(sec.groups)
	w.writeStrings(sec.rules)
	w.writeSubRules(sec.subRules)

	if len(sec.proxies) > 0 {
		w.writeByte('P')
		w.writeMapSlice(sec.proxies)
	}

	if len(sec.authoredProviders) > 0 {
		w.writeByte('A')
		w.writeMap(sec.authoredProviders)
	}

	w.writeString(title)
	w.writeString(filename)
	w.writeInt(updateInterval)

	var sum [32]byte
	w.h.Sum(sum[:0])

	return sum
}

func (w *digestWriter) writeByte(b byte) {
	w.num[0] = b
	_, _ = w.h.Write(w.num[:1])
}

func (w *digestWriter) writeInt(v int) {
	w.writeByte('i')
	b := strconv.AppendInt(w.num[:0], int64(v), 10)
	b = append(b, ';')
	_, _ = w.h.Write(b)
}

func (w *digestWriter) writeBool(v bool) {
	if v {
		w.writeByte('T')
		return
	}

	w.writeByte('F')
}

func (w *digestWriter) writeString(s string) {
	b := append(w.num[:0], 's')
	b = strconv.AppendInt(b, int64(len(s)), 10)
	b = append(b, ':')
	_, _ = w.h.Write(b)
	_, _ = io.WriteString(w.h, s)
}

func (w *digestWriter) writeStrings(ss []string) {
	b := append(w.num[:0], '[')
	b = strconv.AppendInt(b, int64(len(ss)), 10)
	b = append(b, ';')
	_, _ = w.h.Write(b)

	for _, s := range ss {
		w.writeString(s)
	}
}

func (w *digestWriter) writeMapSlice(ms []map[string]any) {
	b := append(w.num[:0], 'L')
	b = strconv.AppendInt(b, int64(len(ms)), 10)
	b = append(b, ';')
	_, _ = w.h.Write(b)

	for _, m := range ms {
		w.writeMap(m)
	}
}

func (w *digestWriter) writeSubRules(subRules map[string][]string) {
	b := append(w.num[:0], 'R')
	b = strconv.AppendInt(b, int64(len(subRules)), 10)
	b = append(b, ';')
	_, _ = w.h.Write(b)

	if len(subRules) == 0 {
		return
	}

	keys := make([]string, 0, len(subRules))
	for k := range subRules {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	for _, k := range keys {
		w.writeString(k)
		w.writeStrings(subRules[k])
	}
}

func (w *digestWriter) writeMap(m map[string]any) {
	b := append(w.num[:0], '{')
	b = strconv.AppendInt(b, int64(len(m)), 10)
	b = append(b, ';')
	_, _ = w.h.Write(b)

	if len(m) == 0 {
		return
	}

	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	for _, k := range keys {
		w.writeString(k)
		w.writeValue(m[k])
	}
}

func (w *digestWriter) writeValue(v any) {
	switch val := v.(type) {
	case string:
		w.writeString(val)
	case int:
		w.writeInt(val)
	case bool:
		w.writeBool(val)
	case []string:
		w.writeStrings(val)
	case map[string]any:
		w.writeMap(val)
	case []map[string]any:
		w.writeMapSlice(val)
	default:
		// Length-prefixed fallback for any future scalar type added to proxy/group maps.
		w.writeByte('?')
		w.writeString(fmt.Sprintf("%T", val))
		w.writeString(fmt.Sprint(val))
	}
}
