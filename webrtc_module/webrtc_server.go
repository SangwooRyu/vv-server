package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/interceptor/pkg/gcc"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/sdp/v3"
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

var api *webrtc.API
var peerConnections map[uint64]*PeerConnection
var pcMapMutex sync.Mutex

var clientCounter uint64
var contentRoot = "../static"

func main() {
	signalingIP := "0.0.0.0:9005"

	clientCounter = 0
	peerConnections = make(map[uint64]*PeerConnection)

	// Set WebRTC
	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetSCTPMaxReceiveBufferSize(16 * 1024 * 1024)

	i := &interceptor.Registry{}
	m := NewMediaEngine()

	congestionController, err := cc.NewInterceptor(func() (cc.BandwidthEstimator, error) {
		return gcc.NewSendSideBWE(gcc.SendSideBWEMinBitrate(250000*30*8), gcc.SendSideBWEInitialBitrate(250000*30*8), gcc.SendSideBWEMaxBitrate(500_000_000))
	})
	if err != nil {
		panic(err)
	}

	congestionController.OnNewPeerConnection(func(id string, estimator cc.BandwidthEstimator) {
		println("NEW BW ESTIMATOR")
		peerConnections[clientCounter-1].estimator = estimator
	})

	i.Add(congestionController)
	if err = webrtc.ConfigureTWCCHeaderExtensionSender(m, i); err != nil {
		panic(err)
	}

	responder, _ := nack.NewResponderInterceptor()
	i.Add(responder)

	m.RegisterFeedback(webrtc.RTCPFeedback{Type: webrtc.TypeRTCPFBTransportCC}, webrtc.RTPCodecTypeVideo)
	if err := m.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: sdp.TransportCCURI}, webrtc.RTPCodecTypeVideo); err != nil {
		panic(err)
	}
	generator, err := twcc.NewSenderInterceptor(twcc.SendInterval(10 * time.Millisecond))
	if err != nil {
		panic(err)
	}

	i.Add(generator)

	nackGenerator, _ := nack.NewGeneratorInterceptor()
	i.Add(nackGenerator)
	api = webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine), webrtc.WithInterceptorRegistry(i), webrtc.WithMediaEngine(m))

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
			// Get frame from proxy = channel (maybe ring channel)
			if pc.isReady {
				frameNr, frameIdx, ts, frame := pc.transcoder.NextFrame()
				go pc.SendFrame(pc.transcoder.EncodeFrame(frame, frameNr, frameIdx, ts))
			}
		}
		pcMapMutex.Unlock()
	}
}

func getCodecCapability() webrtc.RTPCodecCapability {
	videoRTCPFeedback := []webrtc.RTCPFeedback{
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

func NewMediaEngine() *webrtc.MediaEngine {
	m := &webrtc.MediaEngine{}
	if err := m.RegisterDefaultCodecs(); err != nil {
		panic(err)
	}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: getCodecCapability(),
		PayloadType:        5,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		panic(err)
	}
	m.RegisterFeedback(webrtc.RTCPFeedback{Type: "nack"}, webrtc.RTPCodecTypeVideo)
	m.RegisterFeedback(webrtc.RTCPFeedback{Type: "nack", Parameter: "pli"}, webrtc.RTPCodecTypeVideo)
	return m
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
