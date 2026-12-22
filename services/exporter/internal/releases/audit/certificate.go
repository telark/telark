package audit

import (
	"crypto/tls"
	"fmt"
	"os"
	"time"
)

func (c *certificate) current(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if seen := c.stat(); seen != c.seen {
		if err := c.load(seen); err != nil {
			lg.Error(fmt.Sprintf(logReload, err.Error()))
		}
	}
	return c.loaded, nil
}

// The stamps are taken before the files are read: a swap in between shows as another change on the next handshake.
func (c *certificate) load(seen stamps) error {
	c.seen = seen
	pair, err := tls.LoadX509KeyPair(c.certFile, c.keyFile)
	if err != nil {
		return err
	}
	c.loaded = &pair
	return nil
}

func (c *certificate) stat() stamps {
	return stamps{modified(c.certFile), modified(c.keyFile)}
}

func modified(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
