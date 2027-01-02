package ast

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

var _ json.Unmarshaler = (*Path)(nil)

type Path []PathElement

type PathElement interface {
	isPathElement()
}

var (
	_ PathElement = PathIndex(0)
	_ PathElement = PathName("")
)

func (path Path) String() string {
	if path == nil {
		return ""
	}
	var str bytes.Buffer
	for i, v := range path {
		switch v := v.(type) {
		case PathIndex:
			fmt.Fprintf(&str, "[%d]", v)
		case PathName:
			if i != 0 {
				str.WriteByte('.')
			}
			str.WriteString(string(v))
		default:
			panic(fmt.Sprintf("unknown type: %T", v))
		}
	}
	return str.String()
}

func (path *Path) UnmarshalJSON(b []byte) error {
	var vs []any
	err := json.Unmarshal(b, &vs)
	if err != nil {
		return err
	}

	*path = make([]PathElement, 0, len(vs))
	for _, v := range vs {
		switch v := v.(type) {
		case string:
			*path = append(*path, PathName(v))
		case int:
			*path = append(*path, PathIndex(v))
		case float64:
			// A path index is a non-negative integer; do not silently
			// truncate a fractional or out-of-range JSON number.
			if v < 0 || v != math.Trunc(v) || v >= math.Ldexp(1, strconv.IntSize-1) {
				return fmt.Errorf("invalid path index: %v", v)
			}
			*path = append(*path, PathIndex(int(v)))
		default:
			return fmt.Errorf("unknown path element type: %T", v)
		}
	}
	return nil
}

type PathIndex int

func (PathIndex) isPathElement() {}

type PathName string

func (PathName) isPathElement() {}
