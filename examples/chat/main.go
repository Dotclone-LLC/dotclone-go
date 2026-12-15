// A short conversation with a chat agent. Agent replies use credit.
//
//	DOTCLONE_API_KEY=sk_live_... AGENT_ID=... go run ./examples/chat
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	dotclone "github.com/Dotclone-LLC/dotclone-go"
)

func main() {
	ctx := context.Background()
	client, err := dotclone.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	chat, err := client.Chats.Start(ctx, os.Getenv("AGENT_ID"), dotclone.Params{"customer_name": "Ana"})
	if err != nil {
		log.Fatal(err)
	}
	id := chat.String("session_id")
	reply, err := client.Chats.SendMessage(ctx, id, "Do you have a table for two tonight?")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(reply.String("response"))
	if _, err := client.Chats.End(ctx, id, dotclone.Params{"reason": "completed"}); err != nil {
		log.Fatal(err)
	}
}
