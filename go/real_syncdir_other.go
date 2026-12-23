//go:build !unix

package outside

// canSyncDir は dir を fsync できる OS か (windows は 読むために開いた dir を flush できない)。
const canSyncDir = false
