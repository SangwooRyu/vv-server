package main

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Frame struct {
	ClientID  uint32
	FrameLen  uint32
	FrameNr   uint32
	FrameIdx  uint32
	Quality   uint32
	Timestamp int64
	Data      []byte
}

type MPD struct {
	XMLName       xml.Name `xml:"MPD"`
	MediaDuration int64    `xml:"mediaDuration,attr"`
	MediaFPS      int64    `xml:"mediaFPS,attr"`
	Periods       []Period `xml:"Period"`
}

type Period struct {
	AdaptationSets []AdaptationSet `xml:"AdaptationSet"`
}

type AdaptationSet struct {
	Representations []Representation `xml:"Representation"`
}

type Representation struct {
	ID             int             `xml:"id,attr"`
	Codec          string          `xml:"codec,attr"`
	Bandwidth      uint32          `xml:"bandwidth,attr"`
	MimeType       string          `xml:"mimeType,attr"`
	FrameTemplates []FrameTemplate `xml:"FrameTemplate"`
}

type FrameTemplate struct {
	Media       string `xml:"media,attr"`
	StartNumber int    `xml:"startNumber,attr"`
}

type Transcoder interface {
	SetContentInfo(contentName string, startIdx uint32)
	UpdateBitrate(bitrate uint32)
	EncodeFrame(data []byte, framecounter uint32, frameidx uint32, quality uint32, ts int64) *Frame
	IsReady() bool
	GetEstimatedBitrate() uint32
	GetFrameCounter() uint32
	GetTargetQuality() uint32
	NextFrame() (uint32, uint32, uint32, int64, []byte)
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

func readSingleFile(contentPath string) []byte {
	content, err := os.ReadFile(contentPath)
	if err != nil {
		return nil
	}
	return content
}

func readMPD(contentRoot string, contentName string) *MPD {
	filepath := contentRoot + "/" + contentName + "/manifest.mpd"

	xmlFile, err := os.Open(filepath)
	if err != nil {
		fmt.Printf("Failed to open MPD file: %v\n", err)
		return nil
	}
	defer xmlFile.Close()

	byteValue, _ := io.ReadAll(xmlFile)

	var manifest MPD

	err = xml.Unmarshal(byteValue, &manifest)
	if err != nil {
		fmt.Printf("Failed to parse XML: %v\n", err)
		return nil
	}

	return &manifest
}

type TranscoderFiles struct {
	contentRoot   string
	contentName   string
	targetQuality uint32

	frameCounter uint32
	isReady      bool
	fileCounter  uint32
	//lEnc             *LayeredEncoder
	estimatedBitrate uint32
	prevFrameTime    int64
	frameRate        uint32
	mediaDuration    uint32

	mpd *MPD
}

func (f *Frame) Bytes() []byte {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, f.ClientID)
	binary.Write(buf, binary.BigEndian, f.FrameLen)
	binary.Write(buf, binary.BigEndian, f.FrameNr)
	binary.Write(buf, binary.BigEndian, f.Data)
	return buf.Bytes()
}

func NewTranscoderFile(contentRoot string) *TranscoderFiles {
	return &TranscoderFiles{contentRoot, "", 0, 0, false, 0, 0, 0, 0, 0, nil}
}

func (t *TranscoderFiles) SetContentInfo(contentName string, startIdx uint32) {
	t.contentName = contentName
	t.mpd = readMPD(t.contentRoot, t.contentName)
	t.frameRate = uint32(t.mpd.MediaFPS)
	t.mediaDuration = uint32(t.mpd.MediaDuration)
	// Read Template = t.mpd.Periods[0].AdaptationSets[0].Representations[t.targetQuality].FrameTemplates[0].Media
	t.fileCounter = startIdx % t.mediaDuration
	t.frameCounter = startIdx - 1
}

func (t *TranscoderFiles) UpdateBitrate(bitrate uint32) {
	t.estimatedBitrate = uint32(float64(bitrate) * 0.9)

	targetQuality := 0
	repres := t.mpd.Periods[0].AdaptationSets[0].Representations
	num_repres := len(repres)
	for idx := 0; idx < num_repres-1; idx++ {
		if t.estimatedBitrate >= repres[idx].Bandwidth && t.estimatedBitrate < repres[idx+1].Bandwidth {
			targetQuality = idx
		}
	}
	if t.estimatedBitrate >= repres[num_repres-1].Bandwidth {
		targetQuality = num_repres - 1
	}

	t.targetQuality = uint32(targetQuality)

	//bw := float32(t.estimatedBitrate) / 1000000.0
	// fmt.Printf("Current target quality: %d on BW %f Mbps\n", t.targetQuality, bw)
}

func (t *TranscoderFiles) NextFrame() (uint32, uint32, uint32, int64, []byte) {
	sleepTime := int64(1000/t.frameRate) - (time.Now().UnixMilli() - t.prevFrameTime)
	if sleepTime > 0 {
		time.Sleep(time.Duration(sleepTime) * time.Millisecond)
	}
	now := time.Now().UnixMilli()
	t.prevFrameTime = now
	t.frameCounter++
	currentCounter := t.fileCounter

	// Load file and return
	// Target Quality
	targetTemplate := t.mpd.Periods[0].AdaptationSets[0].Representations[t.targetQuality].FrameTemplates[0].Media
	frameString := fmt.Sprintf("%04d", currentCounter)
	targetPath := strings.Replace(targetTemplate, "$frame%04d$", "frame"+frameString, 1)
	content := readSingleFile(t.contentRoot + targetPath)

	t.fileCounter = (t.fileCounter + 1) % t.mediaDuration
	//frame_nr, frame_idx, quality, ts, content
	return t.frameCounter, currentCounter, t.targetQuality, now, content
}

func (t *TranscoderFiles) EncodeFrame(data []byte, framecounter uint32, frameidx uint32, quality uint32, ts int64) *Frame {
	prefixBytes := make([]byte, 20)
	binary.LittleEndian.PutUint32(prefixBytes[0:4], framecounter)
	binary.LittleEndian.PutUint32(prefixBytes[4:8], frameidx)
	binary.LittleEndian.PutUint32(prefixBytes[8:12], quality)
	binary.LittleEndian.PutUint64(prefixBytes[12:20], uint64(ts))

	data_with_frame_info := append(prefixBytes, data...)

	// I did not changed length of data to len(data_with_frame_info) as it will be parsed in packetizer
	rFrame := Frame{1, uint32(len(data)), framecounter, frameidx, quality, ts, data_with_frame_info}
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

func (t *TranscoderFiles) GetTargetQuality() uint32 {
	return uint32(t.targetQuality)
}
