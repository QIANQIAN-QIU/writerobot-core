//go:build !windows

package engine

import "fmt"

func ListPorts() []string { return nil }

func OpenSerial(port string, baud int) (SerialConn, error) {
	return nil, fmt.Errorf("串口仅支持 Windows 平台")
}
