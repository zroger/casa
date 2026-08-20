default:
    @just --list

# build the casa binary into bin/
build:
    go build -ldflags "-X github.com/zroger/casa/cmd.version=$(git describe --tags --always --dirty)" -o bin/casa .

test:
    go test ./...

lint:
    golangci-lint run

fmt:
    go fmt ./...
    go mod tidy

check: fmt lint test

# install git hooks
hooks:
    prek install --prepare-hooks
