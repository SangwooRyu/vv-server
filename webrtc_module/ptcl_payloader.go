package main

import (
	"bytes"
	"encoding/binary"
)

// AV1Payloader payloads AV1 packets
type PointCloudPayloader struct {
}

// Payload fragments a AV1 packet across one or more byte arrays
// See AV1Packet for description of AV1 Payload Header
func (p *PointCloudPayloader) Payload(mtu uint16, payload []byte) (payloads [][]byte) {
	prefixBytes := payload[0:20]
	extractedPayload := payload[20:]

	frame_nr := binary.LittleEndian.Uint32(prefixBytes[0:4])
	frame_idx := binary.LittleEndian.Uint32(prefixBytes[4:8])
	quality := binary.LittleEndian.Uint32(prefixBytes[8:12])
	timestamp := int64(binary.LittleEndian.Uint64(prefixBytes[12:20]))

	payloadDataOffset := uint32(0)
	payloadLen := uint32(len(extractedPayload))
	payloadRemaining := payloadLen
	for payloadRemaining > 0 {
		currentFragmentSize := uint32(1180)
		if payloadRemaining < currentFragmentSize {
			currentFragmentSize = payloadRemaining
		}
		p := NewFramePacket(frame_nr, frame_idx, quality, timestamp, payloadLen, currentFragmentSize, payloadDataOffset, extractedPayload)
		buf := new(bytes.Buffer)

		if err := binary.Write(buf, binary.LittleEndian, p); err != nil {
			panic(err)
		}

		payloads = append(payloads, buf.Bytes())
		payloadDataOffset += currentFragmentSize
		payloadRemaining -= currentFragmentSize
	}
	return payloads
}

func NewPointCloudPayloader() *PointCloudPayloader {
	return &PointCloudPayloader{}
}
