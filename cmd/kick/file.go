package main

import "os"

func ioReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
