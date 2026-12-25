package main

import (
	"adm1warning/internal/server"
	"context"
	"log"
	"os"
)

func main() {
	if err := server.Run(context.Background(), os.Args[1:], nil); err != nil {
		log.Fatal(err)
	}
}
