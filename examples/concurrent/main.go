// Command concurrent demonstrates querying multiple game servers concurrently
// with a shared context timeout.
package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Gasuge/go-gamedig"
)

func main() {
	targets := []gamedig.QueryOptions{
		{Type: "minecraft", Host: "mc.hypixel.net"},
		{Type: "tf2", Host: "127.0.0.1", Port: 27015},
		{Type: "cs2", Host: "127.0.0.1", Port: 27016},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	for _, target := range targets {
		wg.Add(1)
		go func(opts gamedig.QueryOptions) {
			defer wg.Done()
			res, err := gamedig.QueryContext(ctx, opts)
			if err != nil {
				fmt.Printf("[%s @ %s] offline: %v\n", opts.Type, opts.Host, err)
				return
			}
			fmt.Printf("[%s @ %s] %q (%d/%d players, %dms)\n",
				opts.Type, opts.Host, res.Name, res.NumPlayers, res.MaxPlayers, res.Ping)
		}(target)
	}
	wg.Wait()
}
