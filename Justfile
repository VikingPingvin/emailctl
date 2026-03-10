# Show available recipes
default:
    @just --list

# Compile the binary to bin/emailctl
build:
    go build -o bin/emailctl

# Run all tests with verbose output
test:
    go test -v ./...

# Run emailctl directly (e.g. `just run fetch --account myaccount`)
run *args:
    go run . {{args}}

# Remove the bin/ directory and compiled artifacts
clean:
    rm -rf bin

# Format all Go source files
fmt:
    go fmt ./...

# Run go vet to catch common mistakes
vet:
    go vet ./...

# Format, vet, and test — run before committing
check: fmt vet test