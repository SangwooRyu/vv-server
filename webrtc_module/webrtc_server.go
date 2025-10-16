package main

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v3"
)

const (
	Idle     int = 0
	Hello    int = 1
	Offer    int = 2
	Answer   int = 3
	Ready    int = 4
	Finished int = 5
)

var peerConnections map[uint64]*PeerConnection
var pcMapMutex sync.Mutex

var clientCounter uint64
var contentRoot = "../static"

func main() {
	signalingIP := "0.0.0.0:9005"

	clientCounter = 0
	peerConnections = make(map[uint64]*PeerConnection)

	defer func() {
		// CLOSE ALL PEER CONNECTIONS
		for _, p := range peerConnections {
			if cErr := p.webrtcConnection.Close(); cErr != nil {
				fmt.Printf("Cannot close peer connection: %v\n", cErr)
			}
		}
	}()

	var state = Idle
	println("Current state:", state)
	NewWSServer(signalingIP, wsNewUserCb)

	// Infinite loop sending aggregate frames every 33ms
	for {
		pcMapMutex.Lock()
		for _, pc := range peerConnections {
			if pc.isReady {
				frameNr, frameIdx, quality, ts, frame := pc.transcoder.NextFrame()
				go pc.SendFrame(pc.transcoder.EncodeFrame(frame, frameNr, frameIdx, quality, ts))
			}
		}
		pcMapMutex.Unlock()
	}
}

func getCodecCapability() webrtc.RTPCodecCapability {
	videoRTCPFeedback := []webrtc.RTCPFeedback{
		//{Type: "transport-cc", Parameter: ""},
		{Type: "goog-remb", Parameter: ""},
		{Type: "ccm", Parameter: "fir"},
		{Type: "nack", Parameter: ""},
		{Type: "nack", Parameter: "pli"},
	}

	return webrtc.RTPCodecCapability{
		MimeType:     "video/pcm",
		ClockRate:    90000,
		Channels:     0,
		SDPFmtpLine:  "",
		RTCPFeedback: videoRTCPFeedback,
	}
}

func wsNewUserCb(wsConn *websocket.Conn) {
	pcMapMutex.Lock()
	defer pcMapMutex.Unlock()
	fmt.Printf("New Websocket user ID: %d\n", clientCounter)
	peerConnections[clientCounter] = NewPeerConnection(clientCounter, wsConn, wsHandlerMessageCbFunc, contentRoot)
	peerConnections[clientCounter].SetOnConnectedCb(OnPeerConnected)
	peerConnections[clientCounter].SetOnDisconnectedCb(OnPeerDisconnected)
	peerConnections[clientCounter].Init()
	clientCounter++
}

func wsHandlerMessageCbFunc(wsPacket WebsocketPacket, pc *PeerConnection) {
	//println(wsPacket.MessageType, wsPacket.Message)
	fmt.Printf("Message from client %d\n", wsPacket.ClientID)
	switch wsPacket.MessageType {
	case 3: // answer
		answer := webrtc.SessionDescription{}
		if err := json.Unmarshal([]byte(wsPacket.Message), &answer); err != nil {
			panic(err)
		}
		if err := pc.SetRemoteDescription(answer); err != nil {
			panic(err)
		}
		for _, c := range pc.pendingCandidatesString {
			if candidateErr := pc.AddICECandidate(c); candidateErr != nil {
				panic(candidateErr)
			}
		}
	case 4: // candidate
		desc := pc.GetRemoteDescription()
		if desc == nil {
			pc.pendingCandidatesString = append(pc.pendingCandidatesString, wsPacket.Message)
		} else {
			if candidateErr := pc.AddICECandidate(wsPacket.Message); candidateErr != nil {
				panic(candidateErr)
			}
		}
	case 5: // Set content and start
		pc.SetContentInfo(wsPacket.Message)
	default:
		println(fmt.Sprintf("Received non-compliant message type %d", wsPacket.MessageType))
	}
}

func OnPeerConnected(clientID uint64) {

}

func OnPeerDisconnected(clientID uint64) {
	pcMapMutex.Lock()
	defer pcMapMutex.Unlock()
	delete(peerConnections, clientID)
}
