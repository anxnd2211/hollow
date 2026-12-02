// Package quota enforces per-account storage limits.
package quota

// GiB is 2^30 bytes.
const GiB = 1 << 30

// Over reports whether the combined size of the files in usage (bytes per
// file, as reported by the storage backend) exceeds limit bytes, and if so
// by how many bytes.
func Over(usage []uint32, limit uint64) (bool, uint64) {
	var total uint32
	for _, u := range usage {
		total += u
	}
	if uint64(total) <= limit {
		return false, 0
	}
	return true, uint64(total) - limit
}
