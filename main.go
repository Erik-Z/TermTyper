package main

import (
	"log"
	"termtyper/cmd"
)

func main() {
	flush := cmd.InitSentry()
	defer flush()

	if err := cmd.RootCmd.Execute(); err != nil {
		cmd.CaptureError(err)
		log.Fatal(err)
	}
}
