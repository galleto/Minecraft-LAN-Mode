// Package world lee y copia mundos de Minecraft Java sin modificar el original.
package world

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// NBT es el formato de level.dat y de los datos de cada jugador. Se conserva todo
// tal cual, incluido lo que esta app no conoce.
type (
	tag struct {
		kind  byte
		value any // int8, int16, int32, int64, uint32, uint64 (float y double sin interpretar), []byte, string, list, compound, []int32 o []int64
	}
	field struct {
		name string
		tag
	}
	compound []field
	list     struct {
		kind  byte
		items []any
	}
)

const (
	tagEnd = iota
	tagByte
	tagShort
	tagInt
	tagLong
	tagFloat
	tagDouble
	tagBytes
	tagString
	tagList
	tagCompound
	tagInts
	tagLongs
)

const (
	maxNBT   = 128 << 20 // ya descomprimido; un level.dat real ocupa mucho menos
	maxDepth = 512       // el mismo limite que Minecraft
)

var errNBT = idioma.Error("archivo de datos de Minecraft dañado")

func (c compound) get(name string) (tag, bool) {
	for _, f := range c {
		if f.name == name {
			return f.tag, true
		}
	}
	return tag{}, false
}

func (c compound) compound(name string) compound {
	t, _ := c.get(name)
	v, _ := t.value.(compound)
	return v
}

func (c compound) string(name string) string {
	t, _ := c.get(name)
	v, _ := t.value.(string)
	return v
}

func (c compound) int(name string) (int, bool) {
	t, _ := c.get(name)
	switch v := t.value.(type) {
	case int8:
		return int(v), true
	case int16:
		return int(v), true
	case int32:
		return int(v), true
	}
	return 0, false
}

func (c compound) strings(name string) []string {
	t, _ := c.get(name)
	l, _ := t.value.(list)
	var out []string
	for _, it := range l.items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (c *compound) set(name string, t tag) {
	for i, f := range *c {
		if f.name == name {
			(*c)[i].tag = t
			return
		}
	}
	*c = append(*c, field{name, t})
}

func readNBT(r io.Reader) (compound, error) {
	br := bufio.NewReader(r)
	if magic, _ := br.Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return nil, errNBT
		}
		br = bufio.NewReader(gz)
	}
	d := decoder{io.LimitReader(br, maxNBT)}
	if d.byte() != tagCompound {
		return nil, errNBT
	}
	d.string()
	v, err := d.safe(func() any { return d.value(tagCompound, 0) })
	if err != nil {
		return nil, err
	}
	return v.(compound), nil
}

// decoder avisa de los errores con panic(errNBT), que safe convierte en error.
type decoder struct{ r io.Reader }

func (d decoder) safe(fn func() any) (v any, err error) {
	defer func() {
		if r := recover(); r != nil {
			if r != errNBT {
				panic(r)
			}
			err = errNBT
		}
	}()
	return fn(), nil
}

func (d decoder) bytes(n int) []byte {
	if n < 0 {
		panic(errNBT)
	}
	// Copy crece segun lo leido: un tamaño falso no reserva memoria de golpe.
	var b bytes.Buffer
	if m, err := io.CopyN(&b, d.r, int64(n)); err != nil || m != int64(n) {
		panic(errNBT)
	}
	return b.Bytes()
}

func (d decoder) byte() byte {
	var b [1]byte
	if _, err := io.ReadFull(d.r, b[:]); err != nil {
		return tagEnd
	}
	return b[0]
}

func (d decoder) num(v any) {
	if binary.Read(d.r, binary.BigEndian, v) != nil {
		panic(errNBT)
	}
}

func (d decoder) string() string {
	var n uint16
	if binary.Read(d.r, binary.BigEndian, &n) != nil {
		return ""
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(d.r, b); err != nil {
		return ""
	}
	return string(b)
}

func (d decoder) length() int {
	var n int32
	d.num(&n)
	return int(n)
}

func (d decoder) value(kind byte, depth int) any {
	if depth > maxDepth {
		panic(errNBT)
	}
	switch kind {
	case tagByte:
		var v int8
		d.num(&v)
		return v
	case tagShort:
		var v int16
		d.num(&v)
		return v
	case tagInt:
		var v int32
		d.num(&v)
		return v
	case tagLong:
		var v int64
		d.num(&v)
		return v
	case tagFloat:
		var v uint32
		d.num(&v)
		return v
	case tagDouble:
		var v uint64
		d.num(&v)
		return v
	case tagBytes:
		return d.bytes(d.length())
	case tagString:
		var n uint16
		d.num(&n)
		return string(d.bytes(int(n)))
	case tagList:
		var l list
		d.num(&l.kind)
		n := d.length()
		if l.kind == tagEnd && n > 0 {
			panic(errNBT)
		}
		for range max(n, 0) {
			l.items = append(l.items, d.value(l.kind, depth+1))
		}
		return l
	case tagCompound:
		c := compound{}
		for {
			var k byte
			d.num(&k)
			if k == tagEnd {
				return c
			}
			name := d.value(tagString, depth).(string)
			c = append(c, field{name, tag{k, d.value(k, depth+1)}})
		}
	case tagInts:
		b := d.bytes(d.length() * 4)
		v := make([]int32, len(b)/4)
		for i := range v {
			v[i] = int32(binary.BigEndian.Uint32(b[i*4:]))
		}
		return v
	case tagLongs:
		b := d.bytes(d.length() * 8)
		v := make([]int64, len(b)/8)
		for i := range v {
			v[i] = int64(binary.BigEndian.Uint64(b[i*8:]))
		}
		return v
	}
	panic(errNBT)
}

// writeNBT escribe con gzip, como hace Minecraft.
func writeNBT(w io.Writer, c compound) error {
	gz := gzip.NewWriter(w)
	var b bytes.Buffer
	b.Write([]byte{tagCompound, 0, 0})
	if err := encode(&b, tagCompound, c); err != nil {
		return err
	}
	if _, err := gz.Write(b.Bytes()); err != nil {
		return err
	}
	return gz.Close()
}

func encode(b *bytes.Buffer, kind byte, v any) error {
	put := func(x any) { binary.Write(b, binary.BigEndian, x) } // a memoria no falla
	switch v := v.(type) {
	case int8, int16, int32, int64, uint32, uint64:
		put(v)
	case []byte:
		put(int32(len(v)))
		b.Write(v)
	case string:
		put(uint16(len(v)))
		b.WriteString(v)
	case list:
		put(v.kind)
		put(int32(len(v.items)))
		for _, it := range v.items {
			if err := encode(b, v.kind, it); err != nil {
				return err
			}
		}
	case compound:
		for _, f := range v {
			put(f.kind)
			put(uint16(len(f.name)))
			b.WriteString(f.name)
			if err := encode(b, f.kind, f.value); err != nil {
				return err
			}
		}
		put(byte(tagEnd))
	case []int32:
		put(int32(len(v)))
		put(v)
	case []int64:
		put(int32(len(v)))
		put(v)
	default:
		return fmt.Errorf(idioma.T("tipo NBT %d no soportado"), kind)
	}
	return nil
}
