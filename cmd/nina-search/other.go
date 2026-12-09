//go:build !wasip1

// nina-search-plugin is a WASM module only (main.go): GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared ./cmd/nina-search.
package main

func main() {
	println("nina-search-plugin is a WASM module for Nina: GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared")
}
