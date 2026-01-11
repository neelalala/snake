package infrastructure

import (
	"fmt"
	pb "github.com/neelalala/snake/pkg/proto"
	"google.golang.org/protobuf/proto"
	"log"
	"net"
	"sync"
	"time"
)

const (
	MulticastAddress = "239.192.0.4"
	MulticastPort    = 9192
	MaxRetries       = 10
)

type ReceivedMessage struct {
	Payload *pb.GameMessage
	Addr    *net.UDPAddr
}

type pendingMessage struct {
	ReceivedMessage
	lastSent time.Time
	retries  int
}

type NetworkManager struct {
	unicastConn   *net.UDPConn
	multicastConn *net.UDPConn
	incomingCh    chan ReceivedMessage

	multicastAddr *net.UDPAddr

	retryDelay           time.Duration
	mutex                sync.Mutex
	pendingMessages      map[string]*pendingMessage
	lastSentMessages     map[string]time.Time
	lastReceivedMessages map[string]time.Time

	stopCh chan struct{}
}

func NewNetworkManager(port, stateDelayMs int) (*NetworkManager, error) {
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

	retryDelay := time.Duration(stateDelayMs/10) * time.Millisecond
	if retryDelay < 10*time.Millisecond {
		retryDelay = 10 * time.Millisecond
	}

	return &NetworkManager{
		unicastConn:          uConn,
		multicastConn:        mConn,
		incomingCh:           make(chan ReceivedMessage, 100),
		multicastAddr:        groupAddr,
		retryDelay:           retryDelay,
		pendingMessages:      make(map[string]*pendingMessage),
		lastSentMessages:     make(map[string]time.Time),
		lastReceivedMessages: make(map[string]time.Time),
		stopCh:               make(chan struct{}),
	}, nil
}

func (n *NetworkManager) Start() {
	go n.listenLoop(n.unicastConn, "UNICAST")
	go n.listenLoop(n.multicastConn, "MULTICAST")
	go n.maintenanceLoop()
}

func (n *NetworkManager) Stop() {
	close(n.stopCh)
}

func (n *NetworkManager) IncomingMessages() <-chan ReceivedMessage {
	return n.incomingCh
}

func (n *NetworkManager) Send(msg *pb.GameMessage, addr *net.UDPAddr) error {
	if err := n.send(msg, addr); err != nil {
		return err
	}

	if n.RequiresAck(msg) {
		key := n.makeKey(addr, msg.GetMsgSeq())

		n.mutex.Lock()
		n.pendingMessages[key] = &pendingMessage{
			ReceivedMessage: ReceivedMessage{
				Payload: msg,
				Addr:    addr,
			},
			lastSent: time.Now(),
			retries:  0,
		}
		n.mutex.Unlock()
	}

	return nil
}

func (n *NetworkManager) SendMulticast(msg *pb.GameMessage) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return err
	}

	_, err = n.unicastConn.WriteToUDP(data, n.multicastAddr)
	return err
}

func (n *NetworkManager) ProcessAck(msgSeq int64, addr *net.UDPAddr) {
	key := n.makeKey(addr, msgSeq)

	n.mutex.Lock()
	if _, exists := n.pendingMessages[key]; exists {
		delete(n.pendingMessages, key)
	}
	n.mutex.Unlock()
}

func (n *NetworkManager) RequiresAck(msg *pb.GameMessage) bool {
	switch msg.Type.(type) {
	case *pb.GameMessage_Announcement, *pb.GameMessage_Discover, *pb.GameMessage_Ack:
		return false
	default:
		return true
	}
}

func (n *NetworkManager) LastSentTo(addr *net.UDPAddr) time.Time {
	if addr == nil {
		return time.Time{}
	}
	n.mutex.Lock()
	defer n.mutex.Unlock()
	return n.lastSentMessages[addr.String()]
}

func (n *NetworkManager) LastReceivedFrom(addr *net.UDPAddr) time.Time {
	if addr == nil {
		return time.Time{}
	}
	n.mutex.Lock()
	defer n.mutex.Unlock()
	return n.lastReceivedMessages[addr.String()]
}

func (n *NetworkManager) maintenanceLoop() {
	ticker := time.NewTicker(n.retryDelay)
	defer ticker.Stop()

	for {
		select {
		case <-n.stopCh:
			return
		case <-ticker.C:
			n.checkPending()
		}
	}
}

func (n *NetworkManager) listenLoop(conn *net.UDPConn, label string) {
	defer conn.Close()
	buf := make([]byte, 4096)

	log.Printf("[%s] Listening on %s", label, conn.LocalAddr().String())

	for {
		select {
		case <-n.stopCh:
			return
		default:
			conn.SetReadDeadline(time.Now().Add(time.Second))
			readN, addr, err := conn.ReadFromUDP(buf)
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue
				}
				log.Printf("[%s] Read error: %v", label, err)
				continue
			}

			data := make([]byte, readN)
			copy(data, buf[:readN])

			var msg pb.GameMessage
			if err := proto.Unmarshal(data, &msg); err != nil {
				log.Printf("[%s] Invalid proto from %v: %v", label, addr, err)
				continue
			}

			n.mutex.Lock()
			n.lastReceivedMessages[addr.String()] = time.Now()
			n.mutex.Unlock()
			n.incomingCh <- ReceivedMessage{
				Payload: &msg,
				Addr:    addr,
			}
		}
	}
}

func (n *NetworkManager) send(msg *pb.GameMessage, addr *net.UDPAddr) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return err
	}

	_, err = n.unicastConn.WriteToUDP(data, addr)
	if err == nil {
		n.mutex.Lock()
		n.lastSentMessages[addr.String()] = time.Now()
		n.mutex.Unlock()
	}
	return err
}

func (n *NetworkManager) checkPending() {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	now := time.Now()
	for key, pMsg := range n.pendingMessages {
		if now.Sub(pMsg.lastSent) > n.retryDelay {
			if pMsg.retries >= MaxRetries {
				log.Printf("Give up sending msg %d to %s after %d retries",
					pMsg.Payload.GetMsgSeq(), pMsg.Addr, pMsg.retries)
				delete(n.pendingMessages, key)
				continue
			}

			log.Printf("Resending msg %d to %s", pMsg.Payload.GetMsgSeq(), pMsg.Addr)

			data, _ := proto.Marshal(pMsg.Payload)
			_, _ = n.unicastConn.WriteToUDP(data, pMsg.Addr)

			pMsg.lastSent = now
			pMsg.retries++

			n.lastSentMessages[pMsg.Addr.String()] = now
		}
	}
}

func (n *NetworkManager) makeKey(addr *net.UDPAddr, seq int64) string {
	return fmt.Sprintf("%s#%d", addr.String(), seq)
}
