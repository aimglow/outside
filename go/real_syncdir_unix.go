//go:build unix

package outside

// canSyncDir は dir を fsync できる OS か。
const canSyncDir = true
