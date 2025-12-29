package infrastructure

import (
	"fmt"
	"log"
	"net"

	pb "github.com/neelalala/snake/pkg/proto"
	"google.golang.org/protobuf/proto"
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

	groupAddr, err := net.ResolveUDPAddr("udp", "239.192.0.4:9192")
	if err != nil {
		return nil, err
	}

	mConn, err := net.ListenMulticastUDP("udp", nil, groupAddr)
	if err != nil {
		// Не падаем, если порт занят (например, другой копией игры на том же компе),
		// но на localhost это может помешать, если SO_REUSEADDR не сработает автоматом.
		// В Go ListenMulticastUDP обычно пытается использовать SO_REUSEADDR.
		log.Printf("Warning: failed to bind multicast: %v", err)
	}

	// Включаем Loopback, чтобы слышать себя (полезно для отладки, но необязательно)
	// if mConn != nil {
	//    f, _ := mConn.File()
	//    syscall.SetsockoptInt(int(f.Fd()), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, 1)
	// }

	return &NetworkManager{
		unicastConn:   uConn,
		multicastConn: mConn,
		incomingCh:    make(chan ReceivedMessage, 100),
		multicastAddr: groupAddr,
	}, nil
}

func (n *NetworkManager) Start() {
	go n.listenLoop(n.unicastConn, "UNICAST")

	if n.multicastConn != nil {
		go n.listenLoop(n.multicastConn, "MULTICAST")
	}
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
