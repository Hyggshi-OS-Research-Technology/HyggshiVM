package main

import (
	"log"
	"os"

	"hyggshi-vm/internal/core"
	"hyggshi-vm/internal/ui"
)

func main() {
	m, err := core.NewManager()
	if err != nil {
		log.Fatal(err)
	}
	defer m.Close()
	os.Exit(ui.Run(m))
}
