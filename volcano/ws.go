package volcano

import (
	"context"
	"dev.onecall.vip/charlesli/tools_v2/log"
	"github.com/gorilla/websocket"
	"time"
	"ws_adapter/request"
	"ws_adapter/response"
)

type AsrWsClient struct {
	seq             int
	segmentDuration int
	url             string
	connect         *websocket.Conn
	resChan         chan *response.AsrResponse
	sendChan        chan []byte
}

func NewAsrWsClient(url string, duration int) *AsrWsClient {
	return &AsrWsClient{
		seq:             1,
		url:             url,
		segmentDuration: duration,
		resChan:         make(chan *response.AsrResponse),
		sendChan:        make(chan []byte),
	}
}

func (c *AsrWsClient) createConnection(ctx context.Context) error {
	header := request.NewAuthHeader()
	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, c.url, header)
	if err != nil {
		log.Error("dial websocket err:%v", err)
		return err
	}
	log.Info("logId: %s", resp.Header.Get("X-Tt-Logid"))
	c.connect = conn
	return nil
}

func (c *AsrWsClient) sendFullClientRequest() error {
	fcr := request.NewFullClientRequest()
	err := c.connect.WriteMessage(websocket.BinaryMessage, fcr)
	if err != nil {
		log.Error("write message err:%v", err)
		return err
	}
	log.Info("send full client request success")
	return nil
}

func (c *AsrWsClient) RecvMessages() {
	defer close(c.resChan)
	for {
		_, message, err := c.connect.ReadMessage()
		if err != nil {
			log.Error("read message err:%v", err)
			return
		}

		resp := response.ParseResponse(message)

		// 正常的 ASR 结果
		log.Info("ASR Result [seq=%d]: %s", resp.PayloadSequence, resp.PayloadMsg.Result.Text)

		c.resChan <- resp

		// 检查是否结束
		if resp.IsLastPackage {
			log.Info("Received last package, closing")
			return
		}

		if resp.Code != 0 && resp.Code != 1000 {
			log.Error("Error response: code=%d, msg=%s", resp.Code, resp.PayloadMsg.Error)
			return
		}
	}
}

func (c *AsrWsClient) SendMessages() error {
	for {
		select {
		case msg, ok := <-c.sendChan:
			if !ok {
				log.Info("sendChan closed")
				return nil
			}
			err := c.connect.WriteMessage(websocket.TextMessage, msg)
			if err != nil {
				log.Error("write message err:%s", err)
				return err
			}
			log.Info("send message success length:%v", len(msg))
			time.Sleep(100 * time.Millisecond)
		}
	}
	return nil
}

func (c *AsrWsClient) BuildRequest(segment []byte) {
	message := request.NewAudioOnlyRequest(c.seq, segment)
	c.sendChan <- message
	c.seq++
}

func (c *AsrWsClient) ConnectVolcanoAsr() {
	err := c.createConnection(context.Background())
	if err != nil {
		log.Warn("create connection err:%v", err)
	}
	err = c.sendFullClientRequest()
	if err != nil {
		log.Warn("send full client request err:%v", err)
	}
}
