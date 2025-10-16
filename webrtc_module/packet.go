package main

type FramePacket struct {
	FrameNr   uint32
	FrameIdx  uint32
	Quality   uint32
	Timestamp int64
	FrameLen  uint32
	SeqOffset uint32
	SeqLen    uint32
	Data      [1180]byte
}

func NewFramePacket(frameNr, frameIdx, quality uint32, timestamp int64, frameLen, seqLen, seqOffset uint32, dataSubArray []byte) *FramePacket {
	packet := &FramePacket{
		FrameNr:   frameNr,
		FrameIdx:  frameIdx,
		Quality:   quality,
		Timestamp: timestamp,
		FrameLen:  frameLen,
		SeqOffset: seqOffset,
		SeqLen:    seqLen,
	}
	copy(packet.Data[:], dataSubArray[seqOffset:(seqOffset+seqLen)])
	return packet
}
