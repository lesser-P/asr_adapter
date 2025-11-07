package request

import (
	"bytes"
	"github.com/google/uuid"
	"net/http"
	"ws_adapter/common"
	"ws_adapter/config"
)

type AsrRequestHeader struct {
	messageType              common.MessageType
	messageTypeSpecificFlags common.MessageTypeSpecificFlags
	serializationType        common.SerializationType
	compressionType          common.CompressionType
	reservedData             []byte
}

func DefaultHeader() *AsrRequestHeader {
	return &AsrRequestHeader{
		messageType:              common.CLIENT_FULL_REQUEST,
		messageTypeSpecificFlags: common.POS_SEQUENCE,
		serializationType:        common.JSON,
		compressionType:          common.GZIP,
		reservedData:             []byte{0x00},
	}
}

func NewAuthHeader() http.Header {
	reqid := uuid.New().String()
	header := http.Header{}

	header.Add("X-Api-Resource-Id", "volc.bigasr.sauc.duration")
	header.Add("X-Api-Request-Id", reqid)
	header.Add("X-Api-Access-Key", config.GbConfig.Volcano.AccessToken)
	header.Add("X-Api-App-Key", config.GbConfig.Volcano.AppKey)
	return header
}
func (h *AsrRequestHeader) WithMessageTypeSpecificFlags(messageTypeSpecificFlags common.MessageTypeSpecificFlags) *AsrRequestHeader {
	h.messageTypeSpecificFlags = messageTypeSpecificFlags
	return h
}
func (h *AsrRequestHeader) WithMessageType(messageType common.MessageType) *AsrRequestHeader {
	h.messageType = messageType
	return h
}

func (h *AsrRequestHeader) toBytes() []byte {
	header := bytes.NewBuffer([]byte{})
	header.WriteByte(byte(common.PROTOCOL_VERSION<<4 | 1))
	header.WriteByte(byte(h.messageType<<4) | byte(h.messageTypeSpecificFlags))
	header.WriteByte(byte(h.serializationType<<4) | byte(h.compressionType))
	header.Write(h.reservedData)
	return header.Bytes()
}
