//go:build amd64 || arm64

package goid

import (
	"reflect"
	"unsafe"
)

type emptyInterface struct {
	typ  unsafe.Pointer
	data unsafe.Pointer
}

var goidOffset = findGoidOffset()

// gTypeString is how reflect prints the type findGoidOffset looks for.
const gTypeString = "*runtime.g"

func findGoidOffset() uintptr {
	sections, offsets := reflectTypeLinks()
	// The linker sorts each section's type links by type string, so a
	// binary search finds runtime.g without resolving every type in the
	// binary at startup. The full scan stays as a fallback in case that
	// order ever changes.
	for sectionIndex, sectionOffsets := range offsets {
		section := sections[sectionIndex]
		lo, hi := 0, len(sectionOffsets)
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if typeAt(section, sectionOffsets[mid]).String() < gTypeString {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		for ; lo < len(sectionOffsets); lo++ {
			candidate := typeAt(section, sectionOffsets[lo])
			if candidate.String() != gTypeString {
				break
			}
			if offset, ok := goidFieldOffset(candidate); ok {
				return offset
			}
		}
	}
	for sectionIndex, sectionOffsets := range offsets {
		section := sections[sectionIndex]
		for _, offset := range sectionOffsets {
			if offset, ok := goidFieldOffset(typeAt(section, offset)); ok {
				return offset
			}
		}
	}
	panic("failed to find runtime.g type")
}

func typeAt(section unsafe.Pointer, offset int32) reflect.Type {
	var holder any = reflect.TypeOf(0)
	(*emptyInterface)(unsafe.Pointer(&holder)).data = reflectResolveTypeOff(section, offset)
	return holder.(reflect.Type)
}

// goidFieldOffset reports the offset of the goid field when candidate is
// a pointer to the runtime's g struct.
func goidFieldOffset(candidate reflect.Type) (uintptr, bool) {
	if candidate.Kind() != reflect.Pointer || candidate.Elem().Kind() != reflect.Struct {
		return 0, false
	}
	candidate = candidate.Elem()
	if candidate.PkgPath() != "runtime" || candidate.Name() != "g" {
		return 0, false
	}
	field, ok := candidate.FieldByName("goid")
	if !ok {
		panic("failed to find runtime.g.goid field")
	}
	return field.Offset, true
}

// Get returns the runtime's monotonic identity for the current goroutine.
//
//go:nocheckptr
func Get() int64 {
	g := getg()
	return *(*int64)(unsafe.Pointer(g + goidOffset))
}

func getg() uintptr

//go:linkname reflectTypeLinks reflect.typelinks
func reflectTypeLinks() (sections []unsafe.Pointer, offsets [][]int32)

//go:linkname reflectResolveTypeOff reflect.resolveTypeOff
func reflectResolveTypeOff(section unsafe.Pointer, offset int32) unsafe.Pointer
