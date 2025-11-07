package app

import (
	"dev.onecall.vip/charlesli/tools_v2/log"
	"dev.onecall.vip/charlesli/tools_v2/toolkit"
	"flag"
	"ws_adapter/config"
)

func Init() bool {
	filename := flag.String("conf", "config/ws_adapter.conf", "configuration file path and name")
	flag.Parse()

	var err error
	p := &toolkit.Properties{}
	if err = p.ReloadFromFile(*filename); err != nil {
		log.Error("Can not open conf file", *filename, ", Error:", err.Error())
		return false
	}

	log.SetGlobalLevel(p.GetPropertyString("log.level", "info"))
	if err = log.InitLog(p, "log"); err != nil {
		log.Error("Can not open log file", err.Error())
		return false
	}
	config.Init(p)
	// 持续监听配置文件是否变化
	go config.WatchConfig(p, *filename)
	return true
}
