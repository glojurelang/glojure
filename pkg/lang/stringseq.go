package lang

type (
	// StringSeq exposes the Unicode code points of an immutable Go string as
	// Char values, matching Clojure's character sequence semantics.
	StringSeq struct {
		// src is shared by every seq over the same string, so that a
		// node made by Next is three words and not seven.
		src          *stringSeqSource
		i            int
		hash, hasheq uint32
	}

	stringSeqSource struct {
		meta IPersistentMap
		str  []rune
	}
)

var (
	_ ASeq        = (*StringSeq)(nil)
	_ IndexedSeq  = (*StringSeq)(nil)
	_ IDrop       = (*StringSeq)(nil)
	_ IReduceInit = (*StringSeq)(nil)
)

func NewStringSeq(s string, i int) *StringSeq {
	runes := []rune(s)
	if len(runes) == 0 || i >= len(runes) {
		return nil
	}
	return &StringSeq{src: &stringSeqSource{str: runes}, i: i}
}

func (s *StringSeq) xxx_sequential() {}

func (s *StringSeq) Meta() IPersistentMap {
	return s.src.meta
}

func (s *StringSeq) WithMeta(meta IPersistentMap) any {
	if meta == s.src.meta {
		return s
	}
	cpy := *s
	cpy.src = &stringSeqSource{meta: meta, str: s.src.str}
	return &cpy
}

func (s *StringSeq) String() string {
	return aseqString(s)
}

func (s *StringSeq) Seq() ISeq {
	return s
}

func (s *StringSeq) Cons(o any) Conser {
	return aseqCons(s, o)
}

func (s *StringSeq) First() any {
	return NewChar(s.src.str[s.i])
}

func (s *StringSeq) Next() ISeq {
	if s.i+1 >= len(s.src.str) {
		return nil
	}
	return &StringSeq{src: s.src, i: s.i + 1}
}

func (s *StringSeq) More() ISeq {
	return aseqMore(s)
}

func (s *StringSeq) Count() int {
	return len(s.src.str) - s.i
}

func (s *StringSeq) xxx_counted() {}

func (s *StringSeq) Empty() IPersistentCollection {
	return aseqEmpty()
}

func (s *StringSeq) Equals(o any) bool {
	return aseqEquals(s, o)
}

func (s *StringSeq) Equiv(o any) bool {
	return aseqEquiv(s, o)
}

func (s *StringSeq) Hash() uint32 {
	return aseqHash(&s.hash, s)
}

func (s *StringSeq) HashEq() uint32 {
	return aseqHashEq(&s.hasheq, s)
}

func (s *StringSeq) Index() int {
	return s.i
}

func (s *StringSeq) Drop(n int) Sequential {
	ii := s.i + n
	if ii >= len(s.src.str) {
		return nil
	}
	return &StringSeq{src: s.src, i: ii}
}

func (s *StringSeq) ReduceInit(f IFn, init any) any {
	acc := init
	str := s.src.str
	for i := s.i; i < len(str); i++ {
		acc = Apply2(f, acc, NewChar(str[i]))
		if IsReduced(acc) {
			return acc.(IDeref).Deref()
		}
	}
	return acc
}
