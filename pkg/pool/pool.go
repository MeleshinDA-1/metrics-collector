package pool

import "sync"

// Pool нельзя копировать после первого использования.
// Для T используйте указатель на тип с методом Reset на указательном получателе.
type Pool[T interface{ Reset() }] struct {
	items sync.Pool
}

func New[T interface{ Reset() }](newItem func() T) *Pool[T] {
	p := &Pool[T]{}
	if newItem != nil {
		p.items.New = func() any { return newItem() }
	}
	return p
}

func (p *Pool[T]) Get() T {
	if item := p.items.Get(); item != nil {
		return item.(T)
	}
	var zero T
	return zero
}

func (p *Pool[T]) Put(item T) {
	item.Reset()
	p.items.Put(item)
}
