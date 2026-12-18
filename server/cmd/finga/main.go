// Command finga runs the game: every module in one process.
package main

import (
	"os"

	"finga/internal/dependencies"
)

func main() { os.Exit(dependencies.Main()) }
