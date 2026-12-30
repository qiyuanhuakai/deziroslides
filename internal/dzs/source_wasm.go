package dzs

import "os"

// A browser opens byte buffers through OpenReader. It cannot establish the
// file identity or exclusive lock required for a safe desktop save.
func noSpace(error) bool                    { return false }
func inUse(error) bool                      { return false }
func openSource(string) (*os.File, error)   { return nil, os.ErrPermission }
func lockExisting(*os.File) bool            { return false }
func uniqueFile(*os.File, os.FileInfo) bool { return false }
