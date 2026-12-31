package winapi

// Prefix is used by the Windows file of another package alone.
func Prefix() string { return "cmd /c " }

func Suffix() string { return " /q" }
