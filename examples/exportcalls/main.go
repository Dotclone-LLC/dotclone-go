// Save last week's completed calls to calls.csv. Free: only reads.
//
//	DOTCLONE_API_KEY=sk_live_... go run ./examples/exportcalls
package main

import (
	"context"
	"encoding/csv"
	"fmt"
	"log"
	"os"

	dotclone "github.com/Dotclone-LLC/dotclone-go"
)

func main() {
	client, err := dotclone.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	f, err := os.Create("calls.csv")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"id", "to_number", "status", "duration", "created_at"})
	n := 0
	for call, err := range client.Calls.ListAll(context.Background(), dotclone.Params{"status": "completed", "date_range": "last_7_days"}) {
		if err != nil {
			log.Fatal(err)
		}
		_ = w.Write([]string{call.String("id"), call.String("to_number"), call.String("status"), call.String("duration"), call.String("created_at")})
		n++
	}
	w.Flush()
	fmt.Printf("Saved %d calls to calls.csv\n", n)
}
