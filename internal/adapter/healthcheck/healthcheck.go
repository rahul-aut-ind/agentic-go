package healthcheck

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const timeout = 3 * time.Second

var client = &http.Client{Timeout: timeout}

func HTTP(url string) func(context.Context) error {
	return func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("replied %s", resp.Status)
		}
		return nil
	}
}
