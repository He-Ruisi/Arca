package win32

// RecycleBin moves files and directories into the Windows Recycle Bin safely.
type RecycleBin interface {
	MoveToRecycleBin(paths []string) error
}

