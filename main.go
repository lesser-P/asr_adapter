package main

import (
	"dev.onecall.vip/charlesli/tools_v2/log"
	"github.com/gorilla/websocket"
	"net/http"
	"sync"
	"ws_adapter/app"
	"ws_adapter/config"
	"ws_adapter/consts"
	"ws_adapter/service"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许所有来源,生产环境请根据需要限制
	},
}

type ConnInfo struct {
	conn *websocket.Conn
	addr string
	mu   sync.Mutex
}
type Relay struct {
	mu    sync.RWMutex
	connA map[*ConnInfo]bool
	connB *ConnInfo
}

func NewRelay() *Relay {
	return &Relay{
		connA: make(map[*ConnInfo]bool),
	}
}

// 设置A连接
func (r *Relay) AddConnA(conn *websocket.Conn, addr string) *ConnInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	info := &ConnInfo{
		conn: conn,
		addr: addr,
	}

	r.connA[info] = true
	log.Info("服务A已连接: %s (当前A侧连接数：%s)", addr, len(r.connA))
	return info
}

// 移除A连接
func (r *Relay) RemoveConnA(info *ConnInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.connA, info)
	log.Info("服务A断开: %s (当前A侧连接数: %d)", info.addr, len(r.connA))
}

// 设置B连接
func (r *Relay) SetConnB(conn *websocket.Conn, addr string) *ConnInfo {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.connB != nil {
		r.connB.conn.Close()
	}
	r.connB = &ConnInfo{
		conn: conn,
		addr: addr,
	}
	log.Info("服务B已连接: %s", addr)
	return r.connB
}

// 移除B连接
func (r *Relay) RemoveConnB() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.connB != nil {
		log.Info("服务B断开: %s", r.connB.addr)
		r.connB = nil
	}
}

// 从A的某个连接读取并转发到B
func (r *Relay) forwardAtoB(connInfo *ConnInfo) {
	defer r.RemoveConnA(connInfo)
	defer connInfo.conn.Close()

	for {
		messageType, data, err := connInfo.conn.ReadMessage()
		if err != nil {
			log.Info("从A(%s)读取失败: %v", connInfo.addr, err)
			return
		}

		log.Info("A(%s) -> B: 收到 %d 字节数据 (类型: %d)", connInfo.addr, len(data), messageType)

		r.mu.RLock()
		connB := r.connB
		r.mu.RUnlock()

		if connB != nil {
			// 使用连接自己的锁来保护写操作
			connB.mu.Lock()
			err = connB.conn.WriteMessage(messageType, data)
			connB.mu.Unlock()

			if err != nil {
				log.Info("发送到B失败: %v", err)
			}
		} else {
			log.Info("警告: B未连接,丢弃A(%s)的数据", connInfo.addr)
		}
	}
}

func (r *Relay) forwardBtoA(connInfo *ConnInfo) {
	defer r.RemoveConnB()
	defer connInfo.conn.Close()

	for {
		messageType, data, err := connInfo.conn.ReadMessage()
		if err != nil {
			log.Info("从B读取失败: %v", err)
			return
		}

		log.Info("B -> A: 收到 %d 字节数据 (类型: %d)", len(data), messageType)

		r.mu.RLock()
		connsA := make([]*ConnInfo, 0, len(r.connA))
		for conn := range r.connA {
			connsA = append(connsA, conn)
		}
		r.mu.RUnlock()

		if len(connsA) == 0 {
			log.Info("警告: A侧无连接,丢弃B的数据")
			continue
		}

		// 广播到所有A连接
		var wg sync.WaitGroup
		for _, connA := range connsA {
			wg.Add(1)
			go func(ci *ConnInfo) {
				defer wg.Done()

				ci.mu.Lock()
				err = ci.conn.WriteMessage(messageType, data)
				ci.mu.Unlock()

				if err != nil {
					log.Info("发送到A(%s)失败: %v", ci.addr, err)
				}
			}(connA)
		}
		wg.Wait()
	}
}

func main() {
	app.Init()
	relay := NewRelay()

	// 服务A的连接端点(支持多个连接)
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Info("升级A连接失败: %v", err)
			return
		}
		if config.GbConfig.Mode == consts.LocalModel {
			connInfo := relay.AddConnA(conn, r.RemoteAddr)
			relay.forwardAtoB(connInfo)
		} else {
			svc := service.NewVolcanoService(conn)
			svc.Start()
		}

	})

	// 服务B的连接端点
	http.HandleFunc("/asr", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Info("升级B连接失败: %v", err)
			return
		}

		connInfo := relay.SetConnB(conn, r.RemoteAddr)
		relay.forwardBtoA(connInfo)
	})

	// 状态查看端点
	http.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		relay.mu.RLock()
		defer relay.mu.RUnlock()

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("WebSocket中继服务状态\n"))
		w.Write([]byte("====================\n"))
		w.Write([]byte("服务A连接数: "))
		w.Write([]byte(string(rune(len(relay.connA) + '0'))))
		w.Write([]byte("\n"))

		for connInfo := range relay.connA {
			w.Write([]byte("  - " + connInfo.addr + "\n"))
		}

		statusB := "未连接"
		if relay.connB != nil {
			statusB = "已连接: " + relay.connB.addr
		}
		w.Write([]byte("服务B: " + statusB + "\n"))
	})

	log.Info("WebSocket中继服务启动在 %s", config.GbConfig.Port)
	log.Info("服务A连接地址: ws://localhost%s/ws", config.GbConfig.Port)
	log.Info("服务B连接地址: ws://localhost%s/asr", config.GbConfig.Port)
	log.Info("状态查看: http://localhost%s/status", config.GbConfig.Port)

	if err := http.ListenAndServe(config.GbConfig.Port, nil); err != nil {
		log.Error("err:%v", err)
	}
}
