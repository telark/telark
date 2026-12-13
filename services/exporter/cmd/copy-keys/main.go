package main

import (
	"context"
	"os"

	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/rediscopy"
)

func main() {
	os.Exit(rediscopy.Run(context.Background(), os.Args[constants.DefaultIncrementValue:]))
}
