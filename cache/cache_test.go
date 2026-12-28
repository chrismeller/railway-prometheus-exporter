package cache

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestCacheLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := NewCacheWithMaxSize(3)
		defer c.Close()
		c.Set("short", 1, time.Second)
		time.Sleep(2 * time.Second)
		if _, ok := c.Get("short"); ok || c.Size() != 0 {
			t.Fatal("expired entry retained")
		}
		for _, key := range []string{"a", "b", "c"} {
			c.Set(key, key, time.Hour)
			time.Sleep(time.Millisecond)
		}
		c.Get("a")
		time.Sleep(time.Millisecond)
		c.Set("d", "d", time.Hour)
		if _, ok := c.Get("a"); !ok || c.Size() > 3 {
			t.Fatal("recent key evicted or cache over limit")
		}
		if _, ok := c.Get("b"); ok {
			t.Fatal("oldest key retained")
		}
		c.Clear()
		c.Set("stale", 1, time.Second)
		time.Sleep(2 * time.Minute)
		if c.Size() != 0 {
			t.Fatal("background cleanup failed")
		}
	})
}

func TestParallelAccess(t *testing.T) {
	c := NewCache()
	defer c.Close()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				c.Set("key", "value", time.Hour)
				if v, ok := c.Get("key"); !ok || v != "value" {
					t.Error("lost live value")
					return
				}
			}
		})
	}
	wg.Wait()
}
