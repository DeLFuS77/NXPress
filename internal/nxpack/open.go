package nxpack

import (
	"os"
	"sync"
)

// opened is a file opened ahead, or why it could not be.
type opened struct {
	file *os.File
	err  error
}

// ahead opens files in their order, up to a number of them before the one being read.
type ahead struct {
	slots   []chan opened
	room    chan struct{}
	quit    chan struct{}
	feeding sync.WaitGroup
	taken   int
}

func openAhead(paths []string, window int) *ahead {
	a := &ahead{slots: make([]chan opened, len(paths)), room: make(chan struct{}, max(1, window)), quit: make(chan struct{})}
	for i := range a.slots {
		a.slots[i] = make(chan opened, 1)
	}
	a.feeding.Add(1)
	go func() {
		defer a.feeding.Done()
		for i, path := range paths {
			select {
			case a.room <- struct{}{}:
			case <-a.quit:
				return
			}
			a.feeding.Add(1)
			go func(i int, path string) {
				defer a.feeding.Done()
				file, err := os.Open(path)
				a.slots[i] <- opened{file, err}
			}(i, path)
		}
	}()
	return a
}

// next is the file i, opened: the files are taken in their order.
func (a *ahead) next(i int) (*os.File, error) {
	o := <-a.slots[i]
	a.taken = i + 1
	<-a.room
	return o.file, o.err
}

// stop closes the files opened and not taken.
func (a *ahead) stop() {
	close(a.quit)
	a.feeding.Wait()
	for i := a.taken; i < len(a.slots); i++ {
		select {
		case o := <-a.slots[i]:
			if o.file != nil {
				o.file.Close()
			}
		default:
		}
	}
}
