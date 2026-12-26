//go:build !ctrldiag

package diag

// Enabled is false in a normal build: every function below is an empty stub, so a release carries no
// recorder and no log file.
const Enabled = false

type Config struct {
	Version  string
	Elevated bool
	Dirs     []string
	Marker   uintptr
}

func Start(Config) (string, error)                                     { return "", nil }
func Stop()                                                            {}
func Now() int64                                                       { return 0 }
func Hook(Src, uint32, uint32, uint32, uintptr, bool)                  {}
func Decide(Src, Verdict, uint32, uint32, uint32, uintptr, bool, bool) {}
func InjectBefore(Path, uint16, uint16, uint32, bool, int, int)        {}
func InjectAfter(Path, int, int, uint32)                               {}
func SetPath(Path)                                                     {}
func TakePath() Path                                                   { return 0 }
func Slow(Src, int64)                                                  {}
func State(Src, uint8, uint32)                                         {}
func Decision(uint8, uint16, bool, bool, bool)                         {}
func RunBegin(string, uint8)                                           {}
func RunEnd(int)                                                       {}
func Mem(uint8, uint32, uint32, uint32, uint32)                        {}
func Liveness(int, int)                                                {}
func Combo(uint8, uint8, uint8, uint8)                                 {}
func SetHookView(func() (mirror, user, logical uint32))                {}
