package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Frame struct {
	ClientID uint32
	FrameLen uint32
	FrameNr  uint32
	Data     []byte
}

type Transcoder interface {
	UpdateBitrate(bitrate uint32)
	EncodeFrame(data []byte, framecounter uint32, bitrate uint32) *Frame
	IsReady() bool
	GetEstimatedBitrate() uint32
	GetFrameCounter() uint32
	NextFrame() (uint32, []byte)
}

// Code for load from compressed ones
func readFiles(directory string) ([][]byte, []int64, error) {
	var fileContents [][]byte
	var fileSizes []int64

	files, err := os.ReadDir(directory)
	if err != nil {
		return nil, nil, err
	}

	for _, file := range files {
		filePath := filepath.Join(directory, file.Name())

		// Read file content
		content, err := os.ReadFile(filePath)
		if err != nil {
			return nil, nil, err
		}
		fileContents = append(fileContents, content)

		// Get file size
		fileinfo, err := file.Info()
		fileSizes = append(fileSizes, fileinfo.Size())
	}

	return fileContents, fileSizes, nil
}

type TranscoderFiles struct {
	frameCounter uint32
	isReady      bool
	fileCounter  uint32
	//lEnc             *LayeredEncoder
	estimatedBitrate uint32
	prevFrameTime    int64
	frameRate        uint32

	frames [][]byte
}

func (f *Frame) Bytes() []byte {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, f.ClientID)
	binary.Write(buf, binary.BigEndian, f.FrameLen)
	binary.Write(buf, binary.BigEndian, f.FrameNr)
	binary.Write(buf, binary.BigEndian, f.Data)
	return buf.Bytes()
}

func NewTranscoderFile(contentDirectory string, frameRate uint32) *TranscoderFiles {
	//fBytes, _ := ReadBinaryFiles(contentDirectory)
	frames, _, err := readFiles(contentDirectory)
	if err != nil {
		fmt.Println("Error reading file:", err)
	}

	//return &TranscoderFiles{0, true, 0, NewLayeredEncoder(), 0, 0, frameRate, frames}
	return &TranscoderFiles{0, true, 0, 0, 0, frameRate, frames}
}

func (t *TranscoderFiles) UpdateBitrate(bitrate uint32) {
	t.estimatedBitrate = uint32(float64(bitrate) * 0.9)
}

func (t *TranscoderFiles) NextFrame() (uint32, []byte) {
	sleepTime := int64(1000/t.frameRate) - (time.Now().UnixMilli() - t.prevFrameTime)
	if sleepTime > 0 {
		time.Sleep(time.Duration(sleepTime) * time.Millisecond)
	}
	t.prevFrameTime = time.Now().UnixMilli()
	t.frameCounter++
	currentCounter := t.fileCounter
	t.fileCounter = (t.fileCounter + 1) % uint32(len(t.frames))
	return t.frameCounter, t.frames[currentCounter]
}

func (t *TranscoderFiles) EncodeFrame(data []byte, framecounter uint32, bitrate uint32) *Frame {
	rFrame := Frame{1, uint32(len(data)), framecounter, data}
	return &rFrame
}

func (t *TranscoderFiles) IsReady() bool {
	return t.isReady
}

func (t *TranscoderFiles) GetEstimatedBitrate() uint32 {
	return t.estimatedBitrate
}

func (t *TranscoderFiles) GetFrameCounter() uint32 {
	return t.frameCounter
}
