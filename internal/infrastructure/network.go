package infrastructure

import (
	"fmt"
	"log"
	"net"

	pb "github.com/neelalala/snake/pkg/proto"
	"google.golang.org/protobuf/proto"
)

const (
	MulticastAddress = "239.192.0.4"
	MulticastPort    = 9192
)

type ReceivedMessage struct {
	Payload *pb.GameMessage
	Addr    *net.UDPAddr
}

type NetworkManager struct {
	unicastConn   *net.UDPConn
	multicastConn *net.UDPConn
	incomingCh    chan ReceivedMessage

	multicastAddr *net.UDPAddr
}

func NewNetworkManager(port int) (*NetworkManager, error) {
	uAddr, err := net.ResolveUDPAddr("udp", fmt.Sprintf(":%d", port))
	if err != nil {
		return nil, err
	}
	uConn, err := net.ListenUDP("udp", uAddr)
	if err != nil {
		return nil, fmt.Errorf("unicast listen error: %w", err)
	}

	groupAddr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", MulticastAddress, MulticastPort))
	if err != nil {
		return nil, err
	}

	mConn, err := net.ListenMulticastUDP("udp", nil, groupAddr)
	if err != nil {
		return nil, fmt.Errorf("multicast listen error: %w", err)
	}

	return &NetworkManager{
		unicastConn:   uConn,
		multicastConn: mConn,
		incomingCh:    make(chan ReceivedMessage, 100),
		multicastAddr: groupAddr,
	}, nil
}

func (n *NetworkManager) Start() {
	go n.listenLoop(n.unicastConn, "UNICAST")
	go n.listenLoop(n.multicastConn, "MULTICAST")
}

func (n *NetworkManager) IncomingMessages() <-chan ReceivedMessage {
	return n.incomingCh
}

func (n *NetworkManager) Send(msg *pb.GameMessage, addr *net.UDPAddr) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return err
	}

	_, err = n.unicastConn.WriteToUDP(data, addr)
	return err
}

func (n *NetworkManager) SendMulticast(msg *pb.GameMessage) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return err
	}

	_, err = n.unicastConn.WriteToUDP(data, n.multicastAddr)
	return err
}

func (n *NetworkManager) listenLoop(conn *net.UDPConn, label string) {
	defer conn.Close()
	buf := make([]byte, 4096)

	log.Printf("[%s] Listening on %s", label, conn.LocalAddr().String())

	for {
		readN, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			log.Printf("[%s] Read error: %v", label, err)
			continue
		}

		// Копируем данные, так как буфер переиспользуется
		data := make([]byte, readN)
		copy(data, buf[:readN])

		var msg pb.GameMessage
		if err := proto.Unmarshal(data, &msg); err != nil {
			log.Printf("[%s] Invalid proto from %v: %v", label, addr, err)
			continue
		}

		n.incomingCh <- ReceivedMessage{
			Payload: &msg,
			Addr:    addr,
		}
	}
}
