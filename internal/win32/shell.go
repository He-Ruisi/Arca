package win32

// ShellLauncher provides Windows process launch, Explorer selection, and Regedit navigation.
type ShellLauncher interface {
	Launch(exePath, args, workingDir string, runAsAdmin bool) error
	LaunchUWP(aumidOrShellPath, args string) error
	OpenFileLocation(path string) error
	JumpToRegistryKey(regKeyPath string) error
}

