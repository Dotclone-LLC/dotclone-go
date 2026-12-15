// List your agents. Free: makes no calls and uses no credit.
//
//	DOTCLONE_API_KEY=sk_live_... go run ./examples/listagents
package main

import (
	"context"
	"fmt"
	"log"

	dotclone "github.com/Dotclone-LLC/dotclone-go"
)

func main() {
	client, err := dotclone.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	agents, err := client.Agents.List(context.Background(), nil)
	if err != nil {
		log.Fatal(err)
	}
	for _, a := range agents {
		fmt.Println(a.String("id"), a.String("agent_name"))
	}
}
