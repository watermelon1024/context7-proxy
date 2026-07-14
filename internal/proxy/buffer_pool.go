package proxy

import "sync"

const proxyBufferSize = 32 * 1024

type bufferPool struct {
	pool sync.Pool
}

func newBufferPool() *bufferPool {
	return &bufferPool{
		pool: sync.Pool{
			New: func() any {
				return make([]byte, proxyBufferSize)
			},
		},
	}
}

func (pool *bufferPool) Get() []byte {
	return pool.pool.Get().([]byte)
}

func (pool *bufferPool) Put(buffer []byte) {
	if cap(buffer) < proxyBufferSize {
		return
	}
	pool.pool.Put(buffer[:proxyBufferSize])
}
