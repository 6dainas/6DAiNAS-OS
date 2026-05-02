package port

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// IsPortAvailable returns true if the given port is not currently bound.
// protocol must be "tcp" or "udp".
func IsPortAvailable(port int, protocol string) bool {
	addr := fmt.Sprintf(":%d", port)
	switch strings.ToLower(protocol) {
	case "udp":
		ln, err := net.ListenPacket("udp", addr)
		if err != nil {
			return false
		}
		ln.Close()
		return true
	default: // tcp
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return false
		}
		ln.Close()
		return true
	}
}

// GetAvailablePort finds and returns an available port for the given protocol.
// protocol must be "tcp" or "udp".
func GetAvailablePort(protocol string) (int, error) {
	switch strings.ToLower(protocol) {
	case "udp":
		addr, err := net.ResolveUDPAddr("udp", ":0")
		if err != nil {
			return 0, err
		}
		ln, err := net.ListenUDP("udp", addr)
		if err != nil {
			return 0, err
		}
		defer ln.Close()
		return ln.LocalAddr().(*net.UDPAddr).Port, nil
	default: // tcp
		ln, err := net.Listen("tcp", ":0")
		if err != nil {
			return 0, err
		}
		defer ln.Close()
		return ln.Addr().(*net.TCPAddr).Port, nil
	}
}

// GetFreePort is a convenience alias for GetAvailablePort("tcp").
func GetFreePort() (int, error) {
	return GetAvailablePort("tcp")
}

// ListPortsInUse reads /proc/net/tcp and /proc/net/udp and returns the lists
// of TCP and UDP ports currently bound. Returns empty slices on non-Linux systems.
func ListPortsInUse() (tcpPorts []int, udpPorts []int, err error) {
	tcpPorts, _ = readProcNetPorts("/proc/net/tcp")
	tcp6, _ := readProcNetPorts("/proc/net/tcp6")
	tcpPorts = append(tcpPorts, tcp6...)

	udpPorts, _ = readProcNetPorts("/proc/net/udp")
	udp6, _ := readProcNetPorts("/proc/net/udp6")
	udpPorts = append(udpPorts, udp6...)

	return tcpPorts, udpPorts, nil
}

// readProcNetPorts parses a /proc/net/{tcp,udp} file and returns local port numbers.
func readProcNetPorts(path string) ([]int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var ports []int
	scanner := bufio.NewScanner(f)
	first := true
	for scanner.Scan() {
		if first {
			first = false
			continue // skip header
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		parts := strings.SplitN(fields[1], ":", 2)
		if len(parts) != 2 {
			continue
		}
		p64, convErr := strconv.ParseInt(parts[1], 16, 32)
		if convErr != nil {
			continue
		}
		ports = append(ports, int(p64))
	}
	return ports, scanner.Err()
}
