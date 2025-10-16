package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/gorilla/websocket"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/interceptor/pkg/gcc"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/interceptor/pkg/report"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/rtcp"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v3"
)

type RTCPLoggerFactory struct{}

func (f *RTCPLoggerFactory) NewInterceptor(id string) (interceptor.Interceptor, error) {
	fmt.Println("RTCPLoggerFactory.NewInterceptor called for:", id)
	return &RTCPLogger{name: id}, nil
}

type RTCPLogger struct {
	interceptor.NoOp
	name string
}

func (l *RTCPLogger) BindRTCPReader(reader interceptor.RTCPReader) interceptor.RTCPReader {
	return interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		n, attr, err := reader.Read(b, a)
		if n > 0 {
			pkts, parseErr := rtcp.Unmarshal(b[:n])
			if parseErr != nil {
				fmt.Printf("[%s] RTCP unmarshal error: %v\n", l.name, parseErr)
			} else {
				for _, p := range pkts {
					fmt.Printf("[%s] Received RTCP: %T %v\n", l.name, p, p)
				}
			}
		}
		return n, attr, err
	})
}

func (l *RTCPLogger) BindRTCPWriter(writer interceptor.RTCPWriter) interceptor.RTCPWriter {
	return interceptor.RTCPWriterFunc(func(pkts []rtcp.Packet, a interceptor.Attributes) (int, error) {
		for _, pkt := range pkts {
			fmt.Printf("[%s] Sending RTCP: %T %v\n", l.name, pkt, pkt)
		}
		return writer.Write(pkts, a)
	})
}

type ContentMessage struct {
	ContentName string `json:"content_name"`
	StartIdx    int    `json:"start_idx"`
}

type SendMessageCallback func(WebsocketPacket)
type OnDisconnectedCb func(uint64)
type OnConnectedCb func(uint64)

type PeerConnectionFrame struct {
	ClientID   uint64
	FrameNr    uint32
	FrameLen   uint32
	CurrentLen uint32
	FrameData  []byte
}

func NewPeerConnectionFrame(clientID uint64, frameNr uint32, frameLen uint32) *PeerConnectionFrame {
	return &PeerConnectionFrame{clientID, frameNr, frameLen, 0, make([]byte, frameLen)}
}

func (pf *PeerConnectionFrame) IsComplete() bool {
	return pf.CurrentLen == pf.FrameLen
}

// TODO State variable per connection
// TODO Frame queue per connection
type PeerConnection struct {
	websocketConnection     *websocket.Conn
	wbMutex                 sync.Mutex
	webrtcConnection        *webrtc.PeerConnection
	clientID                uint64
	candidatesMux           sync.Mutex
	pendingCandidates       []*webrtc.ICECandidate
	pendingCandidatesString []string
	estimator               cc.BandwidthEstimator
	track                   *TrackLocalCloudRTP
	transcoder              Transcoder

	frames                 map[uint32]*PeerConnectionFrame
	completedFramesChannel *RingChannel
	isReady                bool

	frameResultWriter FrameResultWriter
	currentFrameNr    uint64

	conCb OnConnectedCb
	dscCb OnDisconnectedCb
}

// TODO add offer parameter?
func NewPeerConnection(clientID uint64, websocketConnection *websocket.Conn, wsCb WebsocketCallback, contentRoot string) *PeerConnection {
	// TODO Make new webrtc connection
	// TODO Error checking
	pc := &PeerConnection{
		websocketConnection:     websocketConnection,
		wbMutex:                 sync.Mutex{},
		clientID:                clientID,
		candidatesMux:           sync.Mutex{},
		pendingCandidates:       make([]*webrtc.ICECandidate, 0),
		pendingCandidatesString: make([]string, 0),
		transcoder:              NewTranscoderFile(contentRoot),
		frames:                  make(map[uint32]*PeerConnectionFrame),
		completedFramesChannel:  NewRingChannel(100),
		frameResultWriter:       *NewFrameResultWriter(strconv.Itoa(int(clientID)), 5),
		currentFrameNr:          0,
	}
	pc.StartListeningWebsocket(wsCb)
	return pc
}

func (pc *PeerConnection) NewWebrtcAPI() *webrtc.API {
	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetSCTPMaxReceiveBufferSize(16 * 1024 * 1024)

	i := &interceptor.Registry{}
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

	// Congestion Controller
	congestionController, err := cc.NewInterceptor(func() (cc.BandwidthEstimator, error) {
		return gcc.NewSendSideBWE(gcc.SendSideBWEMinBitrate(250000*30*8), gcc.SendSideBWEInitialBitrate(250000*30*8), gcc.SendSideBWEMaxBitrate(500_000_000))
	})
	if err != nil {
		panic(err)
	}

	congestionController.OnNewPeerConnection(func(id string, estimator cc.BandwidthEstimator) {
		pointerVal := reflect.ValueOf(estimator)
		val := reflect.Indirect(pointerVal)

		lossControllerFieldPtr := val.FieldByName("lossController")
		lossControllerField := reflect.Indirect((lossControllerFieldPtr))

		minBitrateField := lossControllerField.FieldByName("minBitrate")
		ptrToMin := unsafe.Pointer(minBitrateField.UnsafeAddr())
		actualMinPtr := (*int)(ptrToMin)
		*actualMinPtr = 250000 * 30 * 8

		maxBitrateField := lossControllerField.FieldByName("maxBitrate")
		ptrToMax := unsafe.Pointer(maxBitrateField.UnsafeAddr())
		actualMaxPtr := (*int)(ptrToMax)
		*actualMaxPtr = 500_000_000
		pc.SetEstimator(estimator)
	})
	i.Add(congestionController)

	// RTCPReports
	srInterceptor, err := report.NewSenderInterceptor(report.SenderInterval(10 * time.Millisecond))
	if err != nil {
		panic(err)
	}
	rrInterceptor, err := report.NewReceiverInterceptor(report.ReceiverInterval(10 * time.Millisecond))
	if err != nil {
		panic(err)
	}
	i.Add(srInterceptor)
	i.Add(rrInterceptor)

	// TWCC
	if err := m.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: sdp.TransportCCURI}, webrtc.RTPCodecTypeVideo); err != nil {
		panic(err)
	}
	generator, err := twcc.NewSenderInterceptor(twcc.SendInterval(10 * time.Millisecond))
	if err != nil {
		panic(err)
	}
	twccInt, _ := twcc.NewHeaderExtensionInterceptor()
	i.Add(generator)
	i.Add(twccInt)

	// NACK
	responder, _ := nack.NewResponderInterceptor()
	nackGenerator, _ := nack.NewGeneratorInterceptor()
	i.Add(responder)
	i.Add(nackGenerator)

	// Else
	// i.Add(&RTCPLoggerFactory{})

	return webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine), webrtc.WithInterceptorRegistry(i), webrtc.WithMediaEngine(m))
}

func (pc *PeerConnection) Init() {
	api := pc.NewWebrtcAPI()
	webrtcConnection, _ := api.NewPeerConnection(webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{
				URLs: []string{"stun:stun.l.google.com:19302"},
			},
		},
		RTCPMuxPolicy: webrtc.RTCPMuxPolicyRequire,
	})
	pc.webrtcConnection = webrtcConnection
	// ------------------ Callbacks ------------------
	webrtcConnection.OnICECandidate(pc.OnIceCandidateCb)
	webrtcConnection.OnConnectionStateChange(pc.OnConnectionStateChangeCb)
	webrtcConnection.OnTrack(pc.OnTrackCb)
	// -----------------------------------------------
	codecCap := getCodecCapability()
	// codecCap.RTCPFeedback = nil
	videoTrack, err := NewTrackLocalCloudRTP(codecCap, "video", "pion")
	if err != nil {
		panic(err)
	}
	pc.track = videoTrack
	// RTP Sender
	rtpSender, err := webrtcConnection.AddTrack(videoTrack)
	if err != nil {
		panic(err)
	}

	go func() {
		rtpBuf := make([]byte, 1500)
		for {
			if _, _, err := rtpSender.Read(rtpBuf); err != nil {
				//panic(err)
				return
			}
		}
	}()

	go func() {
		for {
			_, _, rtcpErr := rtpSender.ReadRTCP()
			if rtcpErr != nil {
				//panic(rtcpErr)
				return
			}
		}
	}()

	offer, err := pc.webrtcConnection.CreateOffer(nil)
	if err != nil {
	}

	if err = pc.webrtcConnection.SetLocalDescription(offer); err != nil {
	}

	payload, _ := json.Marshal(offer)
	pc.SendWebsocketMessage(WebsocketPacket{uint64(pc.clientID), 2, string(payload)})
}

func (pc *PeerConnection) SetRemoteDescription(answer webrtc.SessionDescription) error {
	pc.webrtcConnection.SetRemoteDescription(answer)
	pc.candidatesMux.Lock()
	for _, c := range pc.pendingCandidates {
		payload := []byte(c.ToJSON().Candidate)
		pc.SendWebsocketMessage(WebsocketPacket{uint64(pc.clientID), 4, string(payload)})
	}
	pc.candidatesMux.Unlock()
	return nil
}

func (pc *PeerConnection) AddICECandidate(candidate string) error {
	return pc.webrtcConnection.AddICECandidate(webrtc.ICECandidateInit{Candidate: candidate})
}

func (pc *PeerConnection) SetEstimator(estimator cc.BandwidthEstimator) {
	pc.estimator = estimator
}
func (pc *PeerConnection) StartListeningWebsocket(wsCb WebsocketCallback) {
	go func() {
		for {
			_, message, err := pc.websocketConnection.ReadMessage()
			if err != nil {
				log.Println("read:", err)
				break
			}
			v := strings.Split(string(message), "@")
			messageType, _ := strconv.ParseUint(v[1], 10, 64)
			wsPacket := WebsocketPacket{uint64(pc.clientID), messageType, v[2]}
			// TODO Potential clash => adding new client => currently reading from it
			// Complete peer connection initilisation
			wsCb(wsPacket, pc)
		}
	}()
}
func (pc *PeerConnection) SendWebsocketMessage(wsPacket WebsocketPacket) {
	s := fmt.Sprintf("%d@%d@%s", wsPacket.ClientID, wsPacket.MessageType, wsPacket.Message)
	pc.wbMutex.Lock()
	defer pc.wbMutex.Unlock()
	err := pc.websocketConnection.WriteMessage(websocket.TextMessage, []byte(s))
	if err != nil {
		panic(err)
	}
}

// TODO Pass global wsHandler?
func (pc *PeerConnection) SetOnConnectedCb(cb OnConnectedCb) {
	pc.conCb = cb
}
func (pc *PeerConnection) SetOnDisconnectedCb(cb OnDisconnectedCb) {
	pc.dscCb = cb
}

// TODO Pass global wsHandler?
func (pc *PeerConnection) OnIceCandidateCb(c *webrtc.ICECandidate) {
	if c == nil {
		return
	}
	pc.candidatesMux.Lock()
	desc := pc.webrtcConnection.RemoteDescription()
	if desc == nil {
		pc.pendingCandidates = append(pc.pendingCandidates, c)
	} else {
		payload := []byte(c.ToJSON().Candidate)
		// TODO WS HANDLER
		pc.SendWebsocketMessage(WebsocketPacket{uint64(pc.clientID), 4, string(payload)})
	}
	pc.candidatesMux.Unlock()
}

// TODO Change implentation => add connection to completed clients
func (pc *PeerConnection) OnConnectionStateChangeCb(s webrtc.PeerConnectionState) {
	fmt.Printf("Peer connection state has changed: %s\n", s.String())
	switch s {
	case webrtc.PeerConnectionStateFailed:
		fmt.Println("Peer connection has gone to failed exiting")
		if err := pc.webrtcConnection.Close(); err != nil {
			fmt.Printf("Failed to close PeerConnection: %v\n", err)
		}
	case webrtc.PeerConnectionStateConnected:
		if pc.conCb != nil {
			pc.conCb(pc.clientID)
		}

		go func() {
			bw_ticker := time.NewTicker(1 * time.Second)
			defer bw_ticker.Stop()

			for range bw_ticker.C {
				if pc.isReady {
					pc.transcoder.UpdateBitrate(pc.GetBitrate())
				}
			}
		}()
	case webrtc.PeerConnectionStateDisconnected:
		if pc.dscCb != nil {
			pc.dscCb(pc.clientID)
		}
	case webrtc.PeerConnectionStateClosed:
		if pc.dscCb != nil {
			pc.dscCb(pc.clientID)
		}
	}
}

// Parameter => connection ID
func (pc *PeerConnection) OnTrackCb(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
	println("OnTrack has been called")
	println("MIME type:", track.Codec().MimeType)
	println("Payload type:", track.PayloadType())

	codecName := strings.Split(track.Codec().RTPCodecCapability.MimeType, "/")
	fmt.Printf("Track of type %d has started: %s \n", track.PayloadType(), codecName)

	// Create buffer to receive incoming track data, using 1300 bytes - header bytes
	buf := make([]byte, 1220)

	// Allows to check if frames are received completely
	// Frame number and corresponding length
	for {
		_, _, readErr := track.Read(buf)
		if readErr != nil {
			panic(readErr)
		}
		// Create a buffer from the byte array, skipping the first 20 WebRTC bytes
		// TODO: mention WebRTC header content explicitly
		bufBinary := bytes.NewBuffer(buf[20:])
		// Read the fields from the buffer into a struct
		var p FramePacket
		err := binary.Read(bufBinary, binary.LittleEndian, &p)
		if err != nil {
			panic(err)
		}
		var frame *PeerConnectionFrame
		var ok bool
		if frame, ok = pc.frames[p.FrameNr]; !ok {
			frame = NewPeerConnectionFrame(pc.clientID, p.FrameNr, p.FrameLen)
			pc.frames[p.FrameNr] = frame
		}
		copy(frame.FrameData[frame.CurrentLen:], p.Data[:])
		frame.CurrentLen += p.SeqLen
		if frame.IsComplete() {
			if frame.FrameNr%100 == 0 {
				println("FRAME COMPLETE ", pc.clientID, p.FrameNr, p.FrameLen)
			}
			// Will drop oldest frame if capacity is full
			pc.completedFramesChannel.In() <- frame
			delete(pc.frames, p.FrameNr)
		}
	}
}

func (pc *PeerConnection) SetContentInfo(message string) {
	var contentInfo ContentMessage
	if err := json.Unmarshal([]byte(message), &contentInfo); err != nil {
		panic(err)
	}

	// fmt.Printf("Start content from %d\n", uint32(contentInfo.StartIdx))
	pc.transcoder.SetContentInfo(contentInfo.ContentName, uint32(contentInfo.StartIdx))
	pc.isReady = true
}

func (pc *PeerConnection) GetBitrate() uint32 {
	return uint32(pc.estimator.GetTargetBitrate())
}

func (pc *PeerConnection) GetFrameCounter() uint32 {
	return uint32(pc.currentFrameNr)
}

func (pc *PeerConnection) GetRemoteDescription() *webrtc.SessionDescription {
	return pc.webrtcConnection.RemoteDescription()
}

func (pc *PeerConnection) SendFrame(frame *Frame) {
	if frame != nil {
		entryTimestamp := frame.Timestamp
		pc.frameResultWriter.CreateRecord(uint32(frame.FrameNr), entryTimestamp, true)
		pc.frameResultWriter.SetActualFrameIdx(uint32(frame.FrameNr), uint32(frame.FrameIdx), true)
		pc.frameResultWriter.SetEstimatedBitrate(uint32(frame.FrameNr), uint32(pc.estimator.GetTargetBitrate()))
		pc.frameResultWriter.SetSizeInBytes(uint32(frame.FrameNr), frame.FrameLen, true)
		pc.frameResultWriter.SetQuality(uint32(frame.FrameNr), uint32(pc.transcoder.GetTargetQuality()))

		pc.track.WriteFrame(frame)
		// if frame.FrameNr%100 == 0 {
		// 	println("MULTIFRAME", frame.FrameNr, pc.clientID, len(frame.Data))
		// }
		pc.frameResultWriter.SetProcessingCompleteTimestamp(uint32(frame.FrameNr), time.Now().UnixMilli(), true)
		pc.frameResultWriter.SaveRecord(uint32(frame.FrameNr), true)
	}
	//pc.currentFrameNr++
}
