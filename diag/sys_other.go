//go:build !windows

package diag

func platformSample() Sample { return Sample{} }
func platformInfo() string   { return "not-windows" }
