package gin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestContextCopyConcurrentStream(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := CreateTestContext(w)

	c.Request, _ = http.NewRequest("POST", "/", nil)

	var wg sync.WaitGroup
	stop := make(chan struct{})

	wg.Add(1)
	go func() {
		defer wg.Done()
		c.Stream(func(w io.Writer) bool {
			select {
			case <-stop:
				return false
			default:
				w.Write([]byte("chunk"))
				return true
			}
		})
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			gc := c.Copy()
			_ = gc.Writer.Status()
			_ = gc.Writer.Size()
			_ = gc.Writer.Written()
		}
		close(stop)
	}()

	wg.Wait()
}
