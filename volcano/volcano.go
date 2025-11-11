package volcano

import (
	"dev.onecall.vip/charlesli/tools_v2/log"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	uuid "github.com/satori/go.uuid"
	"net/http"
	"ws_adapter/common"
	"ws_adapter/response"
)

var DefaultFullClientWsHeader = []byte{0x11, 0x10, 0x11, 0x00}
var DefaultAudioOnlyWsHeader = []byte{0x11, 0x20, 0x11, 0x00}
var DefaultLastAudioWsHeader = []byte{0x11, 0x22, 0x11, 0x00}

type MessageType byte
type ProtocolVersion byte
type MessageTypeSpecificFlags byte
type SerializationType byte
type CompressionType byte

const (
	SERVER_FULL_RESPONSE  = MessageType(0b1001)
	SERVER_ACK            = MessageType(0b1011)
	SERVER_ERROR_RESPONSE = MessageType(0b1111)
	JSON                  = SerializationType(0b0001)
	GZIP                  = CompressionType(0b0001)
)

type AsrClient struct {
	Appid    string
	Token    string
	Cluster  string
	Workflow string
	Format   string
	Codec    string
	Rate     int // 采样率
	SegSize  int
	Url      string
}

func BuildAsrClient(id, token, cluster, url string) *AsrClient {
	return &AsrClient{
		Workflow: "audio_in,resample,partition,vad,fe,decode",
		Token:    token,
		Cluster:  cluster,
		Format:   "wav",
		Codec:    "raw",
		Rate:     8000,
		SegSize:  160000,
		Appid:    id,
		Url:      url,
	}
}

// RequestAsr 修正：支持分段发送音频数据
func (client *AsrClient) RequestAsr(audioData []byte) (response.AsrResponse, error) {
	// set token header
	var tokenHeader = http.Header{"Authorization": []string{fmt.Sprintf("Bearer;%s", client.Token)}}
	c, _, err := websocket.DefaultDialer.Dial(client.Url, tokenHeader)
	if err != nil {
		log.Error("dial err:%v", err)
		return response.AsrResponse{}, err
	}
	defer c.Close()
	// 1. send full client request
	req := client.constructRequest()
	payload := common.GzipCompress(req)
	payloadSize := len(payload)
	payloadSizeArr := make([]byte, 4)
	binary.BigEndian.PutUint32(payloadSizeArr, uint32(payloadSize))

	fullClientMsg := make([]byte, len(DefaultFullClientWsHeader))
	copy(fullClientMsg, DefaultFullClientWsHeader)
	fullClientMsg = append(fullClientMsg, payloadSizeArr...)
	fullClientMsg = append(fullClientMsg, payload...)

	err = c.WriteMessage(websocket.BinaryMessage, fullClientMsg)
	if err != nil {
		log.Error("fail to write full request, err:%v", err)
		return response.AsrResponse{}, err
	}

	_, msg, err := c.ReadMessage()
	if err != nil {
		log.Error("fail to read message, err:%v", err)
		return response.AsrResponse{}, err
	}

	asrResponse, err := client.parseResponse(msg)
	if err != nil {
		log.Error("fail to parse response err:%v", err)
		return response.AsrResponse{}, err
	}

	// 分段发送音频数据
	totalSize := len(audioData)
	log.Info("开始发送音频数据，总大小: %d 字节", totalSize)

	for sentSize := 0; sentSize < totalSize; sentSize += client.SegSize {
		lastAudio := false
		endPos := sentSize + client.SegSize

		// 判断是否是最后一段
		if endPos >= totalSize {
			lastAudio = true
			endPos = totalSize
		}

		// 提取当前分段数据
		dataSlice := audioData[sentSize:endPos]

		// 选择正确的消息头
		audioMsg := make([]byte, 4)
		if !lastAudio {
			// 发送中间帧
			copy(audioMsg, DefaultAudioOnlyWsHeader)
		} else {
			// 发送结尾帧
			copy(audioMsg, DefaultLastAudioWsHeader)
		}

		// 压缩并构建消息
		payload = common.GzipCompress(dataSlice)
		payloadSize = len(payload)
		payloadSizeArr = make([]byte, 4)
		binary.BigEndian.PutUint32(payloadSizeArr, uint32(payloadSize))
		audioMsg = append(audioMsg, payloadSizeArr...)
		audioMsg = append(audioMsg, payload...)

		// 发送音频数据
		err = c.WriteMessage(websocket.BinaryMessage, audioMsg)
		if err != nil {
			log.Error("fail to write audio message, err:%v", err)
			return response.AsrResponse{}, err
		}

		// 读取响应
		_, msg, err = c.ReadMessage()
		if err != nil {
			log.Error("fail to read message, err:%v", err)
			return response.AsrResponse{}, err
		}

		// 解析响应
		asrResponse, err = client.parseResponse(msg)
		if err != nil {
			log.Error("fail to parse response err:%v", err)
			return response.AsrResponse{}, err
		}
	}

	return asrResponse, nil
}

func (client *AsrClient) constructRequest() []byte {
	reqid := uuid.NewV4().String()
	req := make(map[string]map[string]interface{})
	req["app"] = make(map[string]interface{})
	req["app"]["appid"] = client.Appid
	req["app"]["cluster"] = client.Cluster
	req["app"]["token"] = client.Token
	req["user"] = make(map[string]interface{})
	req["user"]["uid"] = "berg"
	req["request"] = make(map[string]interface{})
	req["request"]["reqid"] = reqid
	req["request"]["nbest"] = 1
	req["request"]["workflow"] = client.Workflow
	req["request"]["result_type"] = "full"
	req["request"]["sequence"] = 1
	req["audio"] = make(map[string]interface{})
	req["audio"]["format"] = client.Format
	req["audio"]["codec"] = client.Codec
	req["audio"]["rate"] = client.Rate // 使用配置的采样率
	reqStr, _ := json.Marshal(req)
	return reqStr
}

func (client *AsrClient) parseResponse(msg []byte) (response.AsrResponse, error) {
	headerSize := msg[0] & 0x0f
	messageType := msg[1] >> 4
	serializationMethod := msg[2] >> 4
	messageCompression := msg[2] & 0x0f
	payload := msg[headerSize*4:]
	payloadMsg := make([]byte, 0)
	payloadSize := 0

	if messageType == byte(SERVER_FULL_RESPONSE) {
		payloadSize = int(int32(binary.BigEndian.Uint32(payload[0:4])))
		payloadMsg = payload[4:]
	} else if messageType == byte(SERVER_ACK) {
		seq := int32(binary.BigEndian.Uint32(payload[:4]))
		if len(payload) >= 8 {
			payloadSize = int(binary.BigEndian.Uint32(payload[4:8]))
			payloadMsg = payload[8:]
		}
		log.Info("SERVER_ACK seq: %d", seq)
	} else if messageType == byte(SERVER_ERROR_RESPONSE) {
		code := int32(binary.BigEndian.Uint32(payload[:4]))
		payloadSize = int(binary.BigEndian.Uint32(payload[4:8]))
		payloadMsg = payload[8:]
		log.Error("SERVER_ERROR_RESPONSE code: %d, msg: %s", code, string(payloadMsg))
		return response.AsrResponse{}, errors.New(string(payloadMsg))
	}

	if payloadSize == 0 {
		return response.AsrResponse{}, nil // 空响应不报错
	}

	if messageCompression == byte(GZIP) {
		payloadMsg = common.GzipDecompress(payloadMsg)
	}

	var asrResponse = response.AsrResponse{}
	if serializationMethod == byte(JSON) {
		err := json.Unmarshal(payloadMsg, &asrResponse)
		if err != nil {
			log.Error("fail to unmarshal response: %v", err.Error())
			return response.AsrResponse{}, err
		}
	}
	return asrResponse, nil
}
