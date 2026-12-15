// Command analytics initializes or upgrades the local analytics database.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"lingq_upload/internal/storage"
)

func main() {
	path := flag.String("db", ".lingq/analytics.sqlite", "local SQLite database path")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if _, err := storage.Open(context.Background(), *path); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Analytics database ready:", *path)
}
