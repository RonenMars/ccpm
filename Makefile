.PHONY: build install test vet clean

build:
	go build -o ccpm .

install:
	go install .

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f ccpm
