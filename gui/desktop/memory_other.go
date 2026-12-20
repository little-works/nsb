//go:build !windows

package desktop

func kernelMemory(int) (float64, float64) { return 0, 0 }
