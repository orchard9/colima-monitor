.PHONY: build run clean install

build:
	go build -o colima-monitor

run: build
	./colima-monitor

clean:
	rm -f colima-monitor
	go clean

install: build
	cp colima-monitor ~/bin/ || cp colima-monitor /usr/local/bin/

deps:
	go mod download
	go mod tidy

test:
	go test -v ./...
