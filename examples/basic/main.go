// Command basic demonstrates querying a single game server with go-gamedig.
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/Gasuge/go-gamedig"
)

func main() {
	res, err := gamedig.Query(gamedig.QueryOptions{
		Type:          "minecraft",
		Host:          "mc.hypixel.net",
		SocketTimeout: 3 * time.Second,
		MaxAttempts:   2,
	})
	if err != nil {
		log.Fatalf("query failed: %v", err)
	}

	fmt.Printf("Server:  %s\n", res.Name)
	fmt.Printf("Players: %d / %d\n", res.NumPlayers, res.MaxPlayers)
	fmt.Printf("Version: %s\n", res.Version)
	fmt.Printf("Ping:    %d ms\n", res.Ping)
	fmt.Printf("Connect: %s\n", res.Connect)
}
