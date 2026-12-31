package service_test

import (
	"net"
	"testing"

	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/stretchr/testify/assert"
)

func TestPorts(t *testing.T) {
	// Open one port of each kind: a build machine may have none in use.
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	assert.NoError(t, err)
	defer tcp.Close()
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	assert.NoError(t, err)
	defer udp.Close()

	tcpPorts, udpPorts, err := service.NewHealthService().Ports()
	assert.NoError(t, err)

	assert.Contains(t, tcpPorts, tcp.Addr().(*net.TCPAddr).Port)
	assert.Contains(t, udpPorts, udp.LocalAddr().(*net.UDPAddr).Port)
}
