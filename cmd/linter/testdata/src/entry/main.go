package main

import (
	logger "log"
	. "os"
)

func main() {
	logger.Fatal("startup failed")
	Exit(1)
	panic("blocked even in main") // want "do not call panic"
	func() {
		Exit(1) // want "do not call os.Exit outside main"
	}()
}

func helper() {
	(logger.Fatal)("failure") // want "do not call log.Fatal outside main"
	Exit(1)                   // want "do not call os.Exit outside main"
}

type customLogger struct{}

func (customLogger) Fatal(string) {}

func (customLogger) main() {
	logger.Fatal("method") // want "do not call log.Fatal outside main"
}

func allowed() {
	log := customLogger{}
	log.Fatal("custom method")
	panic := func(string) {}
	panic("custom function")
}
