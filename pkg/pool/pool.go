package pool

import "sync"

// Pool нельзя копировать после первого использования.
type Pool[T interface{ Reset() }] struct {
	items sync.Pool
}

func New[T interface{ Reset() }](newItem func() T) *Pool[T] {
	return &Pool[T]{items: sync.Pool{New: func() any { return newItem() }}}
}

func (p *Pool[T]) Get() T {
	return p.items.Get().(T)
}

func (p *Pool[T]) Put(item T) {
	item.Reset()
	p.items.Put(item)
}
