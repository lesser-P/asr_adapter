package config

import (
	"dev.onecall.vip/charlesli/tools_v2/log"
	"dev.onecall.vip/charlesli/tools_v2/toolkit"
	"time"
)

type Config struct {
	Port    string
	Mode    string
	Volcano Volcano
}
type Volcano struct {
	AppKey      string
	AccessToken string
	Cluster     string
	Url         string
}

var GbConfig Config

func Init(p *toolkit.Properties) {
	GbConfig.Port = p.GetPropertyString("port", ":7799")
	GbConfig.Mode = p.GetPropertyString("mode", "local")
	GbConfig.Volcano.AppKey = p.GetPropertyString("volcano.appKey", "")
	GbConfig.Volcano.AccessToken = p.GetPropertyString("volcano.accessToken", "")
	GbConfig.Volcano.Url = p.GetPropertyString("volcano.url", "")
	GbConfig.Volcano.Cluster = p.GetPropertyString("volcano.cluster", "")

}
func WatchConfig(p *toolkit.Properties, filename string) {
	for true {
		err := p.ReloadFromFile(filename)
		if err != nil {
			log.Error("reloadFromFile Err:%v", err)
			return
		}
		Init(p)
		time.Sleep(2 * time.Second)
	}
}
