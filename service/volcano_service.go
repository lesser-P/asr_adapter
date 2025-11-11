package service

import (
	"dev.onecall.vip/charlesli/tools_v2/log"
	"encoding/binary"
	"github.com/gorilla/websocket"
	"ws_adapter/config"
	"ws_adapter/volcano"
)

type VolcanoService struct {
	conn   *websocket.Conn
	client *volcano.AsrClient
	buffer []byte
}

func NewVolcanoService(conn *websocket.Conn) *VolcanoService {
	client := volcano.BuildAsrClient(
		config.GbConfig.Volcano.AppKey,
		config.GbConfig.Volcano.AccessToken,
		config.GbConfig.Volcano.Cluster,
		config.GbConfig.Volcano.Url)
	return &VolcanoService{
		conn:   conn,
		client: client,
		buffer: make([]byte, 0),
	}
}

func (v *VolcanoService) Start() {
	defer v.conn.Close()
	// 读取数据
	for {
		t, msg, err := v.conn.ReadMessage()
		if err != nil {
			log.Warn("read message err:%v", err)
			return
		}
		if t != websocket.BinaryMessage {
			continue
		}
		v.buffer = append(v.buffer, msg...)
		if len(v.buffer) >= 80000 {
			log.Info("start send request")
			wavData := pcmToWav(v.buffer, 8000, 1)
			resp, err2 := v.client.RequestAsr(wavData)
			if err2 != nil {
				log.Error("fail to request asr err:%v", err2)
				return
			}
			if len(resp.Results) > 0 {
				resultText := resp.Results[0].Text
				log.Info("识别文本: %s", resultText)
			}
			v.buffer = make([]byte, 0)
		}
	}
}
func pcmToWav(pcmData []byte, sampleRate int, numChannels int) []byte {
	dataSize := len(pcmData)
	wavHeader := make([]byte, 44)

	// RIFF header
	copy(wavHeader[0:4], "RIFF")
	binary.LittleEndian.PutUint32(wavHeader[4:8], uint32(36+dataSize))
	copy(wavHeader[8:12], "WAVE")

	// fmt chunk
	copy(wavHeader[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wavHeader[16:20], 16)                               // fmt chunk size
	binary.LittleEndian.PutUint16(wavHeader[20:22], 1)                                // PCM format
	binary.LittleEndian.PutUint16(wavHeader[22:24], uint16(numChannels))              // channels
	binary.LittleEndian.PutUint32(wavHeader[24:28], uint32(sampleRate))               // sample rate
	binary.LittleEndian.PutUint32(wavHeader[28:32], uint32(sampleRate*numChannels*2)) // byte rate
	binary.LittleEndian.PutUint16(wavHeader[32:34], uint16(numChannels*2))            // block align
	binary.LittleEndian.PutUint16(wavHeader[34:36], 16)                               // bits per sample

	// data chunk
	copy(wavHeader[36:40], "data")
	binary.LittleEndian.PutUint32(wavHeader[40:44], uint32(dataSize))

	// 合并 header 和 data
	wavData := append(wavHeader, pcmData...)
	return wavData
}
