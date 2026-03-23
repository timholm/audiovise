.PHONY: build test clean

build:
	go build -o bin/audiovise ./...

test:
	go test ./...

clean:
	rm -rf bin/
