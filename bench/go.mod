// This go.mod exists only to fence the benchmark corpus off from the root
// module: `go test ./...` and `go vet ./...` at the repository root do not
// descend into a directory that has its own go.mod. The fix/ and variants/
// overlays are fragments that only compile once laid over their task's base/.
// Each task's base/ is its own module (see bench/<task>/base/go.mod).
module hollow/bench

go 1.25
