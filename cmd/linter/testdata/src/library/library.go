package library

import "os"

func main() {
	os.Exit(1) // want "do not call os.Exit outside main"
}
