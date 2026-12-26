//go:build !windows

package diag

func platformSample() Sample             { return Sample{} }
func platformInfo() string               { return "not-windows" }
func startRaw(*Recorder) (func(), error) { return nil, errNoRaw }
func errno(error) uint32                 { return 0 }
