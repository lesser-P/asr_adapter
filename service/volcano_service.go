package service

import (
	"dev.onecall.vip/charlesli/tools_v2/log"
	"github.com/gorilla/websocket"
	"ws_adapter/config"
	"ws_adapter/process"
	"ws_adapter/volcano"
)

type VolcanoService struct {
	conn    *websocket.Conn
	process *process.AudioProcessor
	client  *volcano.AsrWsClient
}

func NewVolcanoService(conn *websocket.Conn) *VolcanoService {
	processor, _ := process.NewAudioProcessor()
	client := volcano.NewAsrWsClient(config.GbConfig.Volcano.Url, 100)
	return &VolcanoService{
		conn:    conn,
		process: processor,
		client:  client,
	}
}

func (v *VolcanoService) Start() {
	defer v.conn.Close()

	// 连接火山ASR
	v.client.ConnectVolcanoAsr()

	// 启动接收协程
	go v.client.RecvMessages()

	// 启动发送协程
	go v.client.SendMessages()

	// 处理重新采样数据
	go func() {
		for data := range v.process.GetOutputChannel() {
			v.client.BuildRequest(data)
		}
	}()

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
		err = v.process.ProcessIncomingData(msg)
		if err != nil {
			log.Error("process incoming data err:%v", err)
		}
	}
}
