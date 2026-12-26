package core

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestOlcov(t *testing.T) {
	v := os.Getenv("OLCOV")
	if v == "" {
		t.Skip()
	}
	n, _ := strconv.Atoi(v[1:])
	list := List
	if v[0] == 'q' {
		list = Quick
	}
	var folders, files, bytes, busy, twice, twiceBytes atomic.Int64
	seen := make([]map[uint64]bool, 64)
	locks := make([]sync.Mutex, 64)
	for i := range seen {
		seen[i] = map[uint64]bool{}
	}
	turn := make(chan struct{}, n)
	var wg sync.WaitGroup
	var walk func(string)
	walk = func(f string) {
		defer wg.Done()
		turn <- struct{}{}
		t0 := time.Now()
		l, _ := list(f)
		busy.Add(int64(time.Since(t0)))
		<-turn
		folders.Add(1)
		for _, e := range l {
			if e.Dir && !e.Link {
				wg.Add(1)
				go walk(filepath.Join(f, e.Name))
			} else if !e.Link {
				files.Add(1)
				bytes.Add(e.Size)
				if e.Number != 0 {
					k := e.Number % 64
					locks[k].Lock()
					if seen[k][e.Number] {
						twice.Add(1)
						twiceBytes.Add(e.Size)
					}
					seen[k][e.Number] = true
					locks[k].Unlock()
				}
			}
		}
	}
	t0 := time.Now()
	done := make(chan bool)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(20 * time.Second):
				t.Logf("  %.0f s: %d folders %d files", time.Since(t0).Seconds(), folders.Load(), files.Load())
			}
		}
	}()
	wg.Add(1)
	walk(`C:\`)
	wg.Wait()
	close(done)
	t.Logf("OLCOV %s: %.1f s, %d folders, %d files, %.1f GB, a folder %.2f ms, twice %d files %.1f GB", v, time.Since(t0).Seconds(), folders.Load(), files.Load(), float64(bytes.Load())/(1<<30), float64(busy.Load())/float64(folders.Load())/1e6, twice.Load(), float64(twiceBytes.Load())/(1<<30))
}
